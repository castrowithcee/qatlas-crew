package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// startSaved starts a server that saves its session in dir.
func startSaved(t *testing.T, starter pty.Starter, dir string, every time.Duration) *testServer {
	t.Helper()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	return serveOn(t, starter, addr, l, nil, func(o *Options) { o.StateDir, o.SaveEvery = dir, every })
}

func savedState(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	return string(b)
}

func TestRestoreAfterStop(t *testing.T) {
	dir, work, gone := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	fake := newFake()
	s := startSaved(t, fake, dir, time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Command: []string{"tool", "--flag"}, Dir: work, Env: []string{"TOKEN=secret-value"}})
	fake.next(t)
	var second api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Down, Launch: api.Launch{
		Command: []string{"other"}, Dir: gone,
	}}, &second)
	fake.next(t)
	var before api.State
	c.must(api.MethodStateGet, nil, &before)
	s.stop()
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if got := savedState(dir); got == "" || strings.Contains(got, "secret-value") {
		t.Fatalf("saved: %q", got)
	}

	fake = newFake()
	s = startSaved(t, fake, dir, time.Hour)
	term := fake.next(t) // the other one has no folder
	o := term.opts
	if !slices.ContainsFunc(o.Env, func(kv string) bool { return strings.HasPrefix(kv, "QCREW_PANE_ID=pn_") }) {
		t.Errorf("a restored program does not learn its pane: %v", o.Env)
	}
	if term.waitInput(t, "tool --flag"); len(o.Command) > 0 || o.Dir != work {
		t.Errorf("started %v in %q", o.Command, o.Dir)
	}
	c, _ = s.attach(80, 24)
	var after api.State
	c.must(api.MethodStateGet, nil, &after)
	if a, b := encode(before.Spaces), encode(after.Spaces); string(a) != string(b) || after.Notice != "" {
		t.Errorf("restored %s, want %s, notice %q", b, a, after.Notice)
	}
	var third api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &third)
	if slices.Contains([]state.ID{made.Space, made.Tab, made.Pane, second.Pane}, third.Pane) {
		t.Errorf("the ID %s is taken", third.Pane)
	}
}

func TestMissingFolderKeepsThePane(t *testing.T) {
	dir, folder := t.TempDir(), filepath.Join(t.TempDir(), "drive")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	fake := newFake()
	s := startSaved(t, fake, dir, time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Command: []string{"tool", "--flag"}, Dir: folder})
	fake.next(t)
	s.stop()
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	pane := func(c *testClient) api.Pane {
		var st api.State
		c.must(api.MethodStateGet, nil, &st)
		if len(st.Panes) != 1 || st.Panes[0].ID != made.Pane {
			t.Fatalf("panes %+v", st.Panes)
		}
		return st.Panes[0]
	}
	kept := func() bool {
		return strings.Contains(savedState(dir), string(encode(folder))) && strings.Contains(savedState(dir), `["tool","--flag"]`)
	}

	for _, name := range []string{"first", "second"} { // two starts without the folder, each with saves
		fake = newFake()
		s = startSaved(t, fake, dir, 10*time.Millisecond)
		c, _ = s.attach(80, 24)
		c.waitScreen(made.Pane, "could not be started") // a long path wraps the reason
		c.must(api.MethodSpaceRename, api.Rename{ID: made.Space, Name: name}, nil)
		testutil.WaitFor(t, deadline, "the save", func() bool { return strings.Contains(savedState(dir), name) })
		c.must(api.MethodPaneRetry, api.Target{ID: made.Pane}, nil)
		testutil.WaitFor(t, deadline, "the second failure", func() bool { return pane(c).Retry })
		if name == "second" {
			break
		}
		s.stop()
		if !kept() {
			t.Fatalf("folder or command are lost: %s", savedState(dir))
		}
	}
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	c.must(api.MethodPaneRetry, api.Target{ID: made.Pane}, nil)
	term := fake.next(t)
	if term.waitInput(t, "tool --flag"); term.opts.Dir != folder || len(term.opts.Command) > 0 {
		t.Errorf("started %v in %q", term.opts.Command, term.opts.Dir)
	}
	term.print(t, "at work")
	c.waitScreen(made.Pane, "at work")
	testutil.WaitFor(t, deadline, "the status", func() bool { return pane(c).Status == api.StatusRunning })
	c.wantCode(api.CodeNotRunning, api.MethodPaneRetry, api.Target{ID: made.Pane})
	s.stop()
	if !kept() {
		t.Errorf("saved: %s", savedState(dir))
	}
}

func TestSavesWhileRunning(t *testing.T) {
	dir := t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, dir, 10*time.Millisecond)
	c, _ := s.attach(80, 24)
	c.must(api.MethodSpaceCreate, api.SpaceCreate{Name: "kept-name"}, nil)
	term := fake.next(t)
	testutil.WaitFor(t, deadline, "the save", func() bool { return strings.Contains(savedState(dir), "kept-name") })
	// Titles are not saved.
	before := savedState(dir)
	term.print(t, "\x1b]2;a title\x07")
	term.print(t, "x")
	c.waitEvent(state.EvPaneUpdated, func(e api.Event) bool { return e.Info.Title == "a title" })
	if got := savedState(dir); got != before {
		t.Errorf("a title changed the saved state to %s", got)
	}
	// The end of a program is saved too, a little later.
	term.exit(pty.Result{})
	testutil.WaitFor(t, deadline, "the save", func() bool { return savedState(dir) != before })
	if strings.Contains(savedState(dir), "kept-name") {
		t.Errorf("saved: %s", savedState(dir))
	}
}

func TestSignalKeepsPanesOfEndedPrograms(t *testing.T) {
	for _, signalled := range []bool{true, false} {
		dir := t.TempDir()
		fake := newFake()
		s := startSaved(t, fake, dir, time.Hour)
		c, _ := s.attach(80, 24)
		made := c.space(api.Launch{})
		c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, nil)
		terms := []*fakeTerm{fake.next(t), fake.next(t)}
		s.stop() // saves both panes

		fake = newFake()
		s = startSaved(t, fake, dir, time.Hour)
		terms = []*fakeTerm{fake.next(t), fake.next(t)}
		before := savedState(dir)
		c, _ = s.attach(100, 30) // another size than saved
		for _, term := range terms {
			term.exit(pty.Result{})
		}
		testutil.WaitFor(t, deadline, "the panes to close", func() bool {
			var st api.State
			c.must(api.MethodStateGet, nil, &st)
			return len(st.Panes) == 0
		})
		if signalled {
			s.Interrupt()
		}
		s.stop()
		if kept := strings.Count(savedState(dir), `"pane":{`); kept != map[bool]int{true: 2, false: 0}[signalled] {
			t.Errorf("signalled %v: %d panes kept\nbefore %s\nafter %s", signalled, kept, before, savedState(dir))
		}
	}
}

func TestDamagedAndNewerStateAreReported(t *testing.T) {
	for content, want := range map[string]string{
		`{"format":1,"data":{"session":{"id":"se_1","next_id":1,"spaces":[null]}}}`: "could not be read",
		`{"format":2,"data":{}}`: "format 2",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		s := startSaved(t, newFake(), dir, time.Hour)
		c, _ := s.attach(80, 24)
		var st api.State
		c.must(api.MethodStateGet, nil, &st)
		if !strings.Contains(st.Notice, want) {
			t.Errorf("notice %q, want %q", st.Notice, want)
		}
		s.stop()
		if strings.Contains(want, "format") && savedState(dir) != content {
			t.Errorf("the newer state is now %s", savedState(dir))
		}
	}
}

func TestNoticeFollowsSaving(t *testing.T) {
	dir := t.TempDir()
	s := startSaved(t, newFake(), dir, 10*time.Millisecond)
	c, _ := s.attach(80, 24)
	c.must(api.MethodSpaceCreate, api.SpaceCreate{Name: "first"}, nil)
	testutil.WaitFor(t, deadline, "the save", func() bool { return strings.Contains(savedState(dir), "first") })

	// A folder in its place cannot be replaced by a file.
	file := filepath.Join(dir, "state.json")
	testutil.WaitFor(t, deadline, "the folder", func() bool { _ = os.Remove(file); return os.Mkdir(file, 0o700) == nil })
	c.must(api.MethodSpaceCreate, api.SpaceCreate{Name: "second"}, nil)
	c.waitEvent(state.EvNotice, func(e api.Event) bool { return strings.Contains(e.Text, "could not be saved") })
	if _, st := s.attach(80, 24); !strings.Contains(st.Notice, "could not be saved") {
		t.Errorf("a new client gets the notice %q", st.Notice)
	}

	// Windows refuses while the server looks at it.
	testutil.WaitFor(t, deadline, "the folder to go", func() bool { return os.Remove(file) == nil })
	c.waitEvent(state.EvNotice, func(e api.Event) bool { return e.Text == "" })
	if _, st := s.attach(80, 24); st.Notice != "" {
		t.Errorf("the notice stays: %q", st.Notice)
	}
}
