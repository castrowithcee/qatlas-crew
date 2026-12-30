package server

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// keeper is a session whose settings file the test writes.
type keeper struct {
	t            *testing.T
	root, config string
	dir          string // where the session is saved
}

const (
	savingOn  = "format: 1\nsave_contents: true\n"
	savingOff = "format: 1\nsave_contents: false\n"
)

func newKeeper(t *testing.T, settings string) *keeper {
	t.Helper()
	root := t.TempDir()
	k := &keeper{t: t, root: root, config: filepath.Join(root, "config.yaml"), dir: filepath.Join(root, "sessions", "this")}
	if err := os.MkdirAll(k.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	k.set(settings)
	return k
}

func (k *keeper) set(settings string) {
	k.t.Helper()
	if err := os.WriteFile(k.config, []byte(settings), 0o600); err != nil {
		k.t.Fatal(err)
	}
}

func (k *keeper) options(o *Options) {
	o.StateDir, o.SessionsDir, o.ConfigFile = k.dir, filepath.Dir(k.dir), k.config
}

func (k *keeper) start(every time.Duration) (*testServer, *fakeStarter) {
	k.t.Helper()
	addr := testAddr(k.t)
	l, err := proto.Listen(addr)
	if err != nil {
		k.t.Fatal(err)
	}
	fake := newFake()
	return serveOn(k.t, fake, addr, l, nil, k.options, func(o *Options) { o.SaveEvery = every }), fake
}

func (k *keeper) file(pane state.ID) string {
	return filepath.Join(k.dir, contentsFolder, string(pane)+".json")
}

// noFiles checks that no session has contents on the disk.
func (k *keeper) noFiles(when string) {
	k.t.Helper()
	found, err := filepath.Glob(filepath.Join(k.root, "sessions", "*", contentsFolder))
	if err != nil || len(found) > 0 {
		k.t.Errorf("%s there is %v, %v", when, found, err)
	}
}

// wantSaved waits until the file of a pane has a text.
func (s *testServer) wantSaved(pane state.ID, text string) {
	s.t.Helper()
	testutil.WaitFor(s.t, deadline, "the saved "+text, func() bool {
		b, _ := s.loadContents(pane)
		return strings.Contains(string(b), text)
	})
}

// history is everything a pane has, which on Windows starts above the screen.
func (c *testClient) history(pane state.ID) string {
	c.t.Helper()
	var out api.PaneText
	c.must(api.MethodPaneRead, api.PaneRead{Pane: pane, Source: api.SourceHistory}, &out)
	return out.Text
}

func (c *testClient) waitHistory(pane state.ID, want string) {
	c.t.Helper()
	if !testutil.Wait(deadline, func() bool { return c.history(pane) == want }) {
		c.t.Fatalf("pane %s has %q, want %q", pane, c.history(pane), want)
	}
}

func TestContentsComeBack(t *testing.T) {
	k := newKeeper(t, savingOn)
	s, fake := k.start(time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t).say(t, "\x1b[31mred\x1b[m\r\n"+modes+"\x1b[?1003h\x1b[>1u") // on the alternate screen
	s.stop()

	for range 2 { // the second time it was a pane with nothing new
		s, fake = k.start(time.Hour)
		term := fake.next(t)
		c, _ = s.attach(80, 24)
		c.waitHistory(made.Pane, "red\nmain text")
		c.waitStarted(made.Pane)
		if info := c.state().Panes[0]; info.Title != "" {
			t.Errorf("pane %+v", info)
		}
		if err := s.pane(made.Pane).withEmulator(func(emu *vt.Emulator) error {
			if emu.Modes() != (vt.Modes{}) {
				t.Errorf("modes %+v", emu.Modes())
			}
			return nil
		}); err != nil {
			t.Error(err)
		}
		if runtime.GOOS != "windows" {
			c.waitScreen(made.Pane, "main text")
			c.mu.Lock()
			if cell := c.views[made.Pane].Screen().Cells[0]; cell.Text != "r" || cell.Fg != (proto.Color{Kind: proto.ColorIndexed, A: 1}) {
				t.Errorf("first cell %+v", cell)
			}
			c.mu.Unlock()
		}
		if got := term.typed(); got != "" {
			t.Errorf("the program gets %q", got)
		}
		s.stop()
	}
	if runtime.GOOS == "windows" {
		return
	}
	for path, want := range map[string]fs.FileMode{filepath.Dir(k.file(made.Pane)): 0o700, k.file(made.Pane): 0o600} {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != want {
			t.Errorf("%s: %v, %v, want mode %o", path, st, err, want)
		}
	}
}

func TestContentsSurviveACrash(t *testing.T) {
	k := newKeeper(t, savingOn)
	s, fake := k.start(10 * time.Millisecond)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.say(t, "first ")
	s.wantSaved(made.Pane, "first")
	term.say(t, "second")
	s.wantSaved(made.Pane, "first second")

	// What is on the disk now is what a crash leaves.
	crashed := newKeeper(t, savingOn)
	if err := os.RemoveAll(crashed.dir); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, deadline, "a copy", func() bool { // files come and go meanwhile
		_ = os.RemoveAll(crashed.dir)
		return os.CopyFS(crashed.dir, os.DirFS(k.dir)) == nil
	})
	s, fake = crashed.start(time.Hour)
	fake.next(t)
	c, _ = s.attach(80, 24)
	c.waitHistory(made.Pane, "first second")
}

func TestContentsOfProgramsThatEndFirst(t *testing.T) {
	k := newKeeper(t, savingOn)
	s, fake := k.start(time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t)
	s.stop()

	s, fake = k.start(time.Hour)
	c, _ = s.attach(80, 24)
	term := fake.next(t)
	term.say(t, "the last words")
	term.exit(pty.Result{})
	testutil.WaitFor(t, deadline, "the pane to close", func() bool { return len(c.state().Panes) == 0 })
	s.Interrupt()
	s.stop()

	s, fake = k.start(time.Hour)
	fake.next(t)
	c, _ = s.attach(80, 24)
	c.waitHistory(made.Pane, "the last words")
	k.set(savingOff) // and nobody tells the server
	s.stop()
	k.noFiles("after the stop")
}

func TestContentsAreNotSavedByDefault(t *testing.T) {
	for _, settings := range []string{"", "format: 1\n", savingOff, "format: 1\nsave_contents: maybe\n"} {
		k := newKeeper(t, settings)
		if settings == "" {
			if err := os.Remove(k.config); err != nil {
				t.Fatal(err)
			}
		}
		s, fake := k.start(10 * time.Millisecond)
		c, _ := s.attach(80, 24)
		made := c.space(api.Launch{})
		term := fake.next(t)
		term.say(t, "private text")
		saves := func() int {
			s.saveMu.Lock()
			defer s.saveMu.Unlock()
			return len(s.savedPanes)
		}
		testutil.WaitFor(t, deadline, "a save", func() bool { return saves() == 1 })
		term.exit(pty.Result{})
		testutil.WaitFor(t, deadline, "another save", func() bool { return saves() == 0 })
		c.space(api.Launch{})
		fake.next(t).say(t, "private text")
		s.stop()
		k.noFiles("with " + settings)
		if err := filepath.WalkDir(k.root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(path)
			if strings.Contains(string(b), "private") || strings.Contains(strings.TrimPrefix(path, k.root), string(made.Pane)) {
				t.Errorf("%s holds what the pane showed", path)
			}
			return err
		}); err != nil {
			t.Error(err)
		}
	}
}

func TestSwitchingSavingOffRemovesContents(t *testing.T) {
	k := newKeeper(t, savingOff)
	other := filepath.Join(k.root, "sessions", "other", contentsFolder) // of a session without a server
	leaveBehind := func() {
		if err := errors.Join(os.MkdirAll(other, 0o700), os.WriteFile(filepath.Join(other, "pn_1.json"), []byte(`{"format":9}`), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	s, fake := k.start(10 * time.Millisecond)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.say(t, "one")
	for range 3 {
		k.set(savingOn)
		c.must(api.MethodConfigReload, nil, nil)
		s.wantSaved(made.Pane, "one")
		leaveBehind()
		k.set(savingOff)
		c.must(api.MethodConfigReload, nil, nil)
		k.noFiles("after switching off")
	}

	// Without a server the next one does it. A file that cannot be read says nothing.
	k.set(savingOn)
	c.must(api.MethodConfigReload, nil, nil)
	s.wantSaved(made.Pane, "one")
	s.stop()
	leaveBehind()
	k.set("format: 1\nsave_contents: [\n")
	s, fake = k.start(10 * time.Millisecond)
	fake.next(t)
	c, _ = s.attach(80, 24)
	c.waitHistory(made.Pane, "one")
	s.stop()
	if _, err := os.Stat(k.file(made.Pane)); err != nil {
		t.Errorf("an unreadable setting removed the contents: %v", err)
	}
	k.set(savingOff)
	s, fake = k.start(time.Hour)
	fake.next(t)
	k.noFiles("after a start")
	c, _ = s.attach(80, 24)
	if got := c.history(made.Pane); got != "" {
		t.Errorf("the pane shows %q", got)
	}
}

func TestNoFileAppearsAfterSwitchingOff(t *testing.T) {
	k := newKeeper(t, savingOn)
	s, fake := k.start(time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t)
	s.dropContents()
	stop := make(chan struct{})
	var writers sync.WaitGroup
	for n := range 4 {
		writers.Go(func() {
			for i := uint64(0); ; i++ {
				select {
				case <-stop:
					return
				default:
					s.storeContents(made.Pane, []byte{byte(n), byte(i), byte(i >> 8)}, nil, i)
				}
			}
		})
	}
	for range 20 {
		k.set(savingOn)
		if err := s.followContents(); err != nil {
			t.Fatal(err)
		}
		testutil.WaitFor(t, deadline, "a file", func() bool { _, err := os.Stat(k.file(made.Pane)); return err == nil })
		k.set(savingOff)
		if err := s.followContents(); err != nil {
			t.Fatal(err)
		}
		k.noFiles("while writers go on")
	}
	close(stop)
	writers.Wait()
	k.noFiles("at the end")
}

func TestClearingAPaneClearsItsFile(t *testing.T) {
	k := newKeeper(t, savingOn)
	s, fake := k.start(10 * time.Millisecond)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t).say(t, strings.Repeat("old\r\n", 40)+"$ typed")
	c.waitScreen(made.Pane, "$ typed")
	s.wantSaved(made.Pane, "old")
	c.must(api.MethodPaneClear, api.Target{ID: made.Pane}, nil)
	testutil.WaitFor(t, deadline, "the file without the old lines", func() bool {
		text, err := s.loadContents(made.Pane)
		return err == nil && !strings.Contains(string(text), "old") && strings.Contains(string(text), "$ typed")
	})
}

func TestContentsGoWithThePane(t *testing.T) {
	k := newKeeper(t, savingOn)
	s, fake := k.start(10 * time.Millisecond)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t).say(t, "kept")
	var second api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Down}, &second)
	fake.next(t).say(t, "closed")
	s.wantSaved(made.Pane, "kept")
	s.wantSaved(second.Pane, "closed")
	c.must(api.MethodPaneClose, api.Target{ID: second.Pane}, nil)
	gone := func(path string) func() bool {
		return func() bool { _, err := os.Stat(path); return errors.Is(err, os.ErrNotExist) }
	}
	testutil.WaitFor(t, deadline, "the end of the file", gone(k.file(second.Pane)))
	s.stop()

	// Left over from a server that was killed.
	tmp := filepath.Join(k.dir, contentsFolder, ".pn_x.json-1.tmp")
	for _, path := range []string{k.file("pn_x"), tmp} {
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, _ = k.start(10 * time.Millisecond)
	testutil.WaitFor(t, deadline, "the end of the temporary file", gone(tmp))
	testutil.WaitFor(t, deadline, "the end of the file without a pane", gone(k.file("pn_x")))
	s.stop()
	if gone(k.file(made.Pane))() {
		t.Error("the file of the other pane is gone")
	}
}

func TestUnusableContents(t *testing.T) {
	for content, want := range map[string]struct {
		notice string
		kept   bool
	}{
		`{"format":2,"data":{"text":"AAAA"}}`:          {"another format", true},
		`{"format":1,"data":{"text":"private words"}}`: {"could not be read", false},
		`{"format":1,"data":{"text":"cHJpdmF0ZQ=="}}`:  {"could not be read", false},
		`{"format":1,"data":{"te`:                      {"could not be read", false},
		"":                                             {"could not be read", false}, // too large
	} {
		k := newKeeper(t, savingOn)
		s, fake := k.start(time.Hour)
		c, _ := s.attach(80, 24)
		made := c.space(api.Launch{})
		fake.next(t).say(t, "old")
		s.stop()
		if err := os.WriteFile(k.file(made.Pane), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if content == "" {
			if err := os.Truncate(k.file(made.Pane), maxContentsFile+1); err != nil { // takes no space
				t.Fatal(err)
			}
		}
		s, fake = k.start(time.Hour)
		term := fake.next(t)
		c, st := s.attach(80, 24)
		if !strings.Contains(st.Notice, want.notice) {
			t.Errorf("%.40s: notice %q", content, st.Notice)
		}
		term.say(t, "new")
		c.waitHistory(made.Pane, "new")
		s.stop()
		s.log.lacks(t, "private", "words")
		b, err := os.ReadFile(k.file(made.Pane))
		if kept := string(b) == content; err != nil || kept != want.kept {
			t.Errorf("%.40s: kept %v, %v", content, kept, err)
		}
	}
}

// What was there before is neither output of the program nor the screen of its
// agent.
func TestEarlierContentsDeceiveNobody(t *testing.T) {
	const question = " Bash command\r\n Do you want to proceed?\r\n ❯ 1. Yes\r\n   2. No\r\n esc to cancel"
	k := newKeeper(t, savingOn)
	s, fake := k.start(time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	claude := pty.Process{Name: "claude", Args: []string{"claude"}}
	term.front(claude)
	term.say(t, question)
	c.waitStatus(made.Pane, "claude", api.AgentBlocked)
	s.stop()

	s, fake = k.start(time.Hour)
	term = fake.next(t)
	c, _ = s.attach(80, 24)
	if c.waitHistory(made.Pane, strings.ReplaceAll(question, "\r\n", "\n")); runtime.GOOS != "windows" {
		c.waitScreen(made.Pane, "Do you want")
	}
	c.wantCode(api.CodeTimeout, api.MethodPaneWait, api.PaneWait{Pane: made.Pane, Text: "Do you want", TimeoutMS: 1})
	p := s.pane(made.Pane)
	term.front(claude)
	term.say(t, "Welcome")
	c.waitScreen(made.Pane, "Welcome")
	in, ok := p.agentInput()
	if !ok || strings.TrimSpace(in.Screen) != "Welcome" {
		t.Errorf("the rules look at %q, %v", in.Screen, ok)
	}
	if p.asks("claude") {
		t.Error("the earlier question counts")
	}
	term.say(t, "\x1b[2J\x1b[H"+question)
	c.waitStatus(made.Pane, "claude", api.AgentBlocked)
}

func TestNextServerKeepsEarlierContents(t *testing.T) {
	k := newKeeper(t, savingOn)
	fake := newFake()
	h := startHolder(t, fake, 0)
	h.dir = k.dir
	s := h.server(k.options)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t).say(t, "from before")
	c.waitScreen(made.Pane, "from before")
	s.stop()

	h = startHolder(t, fake, 0)
	h.dir = k.dir
	s = h.server(k.options)
	term := fake.next(t)
	term.say(t, "after")
	c, _ = s.attach(80, 24)
	c.waitHistory(made.Pane, "from before\nafter")
	s.leave()
	term.say(t, "wards")
	s = h.server(k.options)
	c, _ = s.attach(80, 24)
	c.waitHistory(made.Pane, "from before\nafterwards")
	if in, ok := s.pane(made.Pane).agentInput(); !ok || in.Screen != "afterwards" {
		t.Errorf("the rules look at %q, %v", in.Screen, ok)
	}
}
