package server

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// pathPane is a pane whose program is in dir, with stat in place of os.Lstat.
func pathPane(t *testing.T, dir string, stat PathStat) (*testServer, *testClient, *fakeTerm, state.ID) {
	t.Helper()
	fake := newFake()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, fake, addr, l, nil, func(o *Options) { o.PathStat = stat })
	c, _ := s.attach(100, 30)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	c.waitStarted(pane)
	term.setDir(dir)
	return s, c, term, pane
}

// folderWith makes files and, for a name with a slash at its end, folders.
func folderWith(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(p, 0o700); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// paths asks until an answer is whole, which a busy machine may not manage at once.
func (c *testClient) paths(pane state.ID) (out api.PanePaths) {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, "all paths", func() bool {
		out = api.PanePaths{}
		c.must(api.MethodPanePaths, api.Target{ID: pane}, &out)
		return !out.Partial
	})
	return out
}

// pathLine is a path as "path kind line column".
func pathLine(p api.PanePath) string {
	return fmt.Sprintf("%s %s %d %d", p.Path, p.Kind, p.Line, p.Column)
}

func TestPathsOfAPane(t *testing.T) {
	dir := folderWith(t, "a.go", "sub/b.go", "with space/c d.txt", "UPPER")
	home := folderWith(t, "h.txt")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	_, c, term, pane := pathPane(t, dir, nil)
	in := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
	abs, slashed := in("sub/b.go"), filepath.ToSlash(in("a.go"))
	link := "file:///" + strings.TrimPrefix(strings.ReplaceAll(filepath.ToSlash(in("with space/c d.txt")), " ", "%20"), "/")
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"see a.go, sub/b.go:12 and ./sub.", []string{in("a.go") + " file 0 0", abs + " file 12 0", in("sub") + " dir 0 0"}},
		{"(sub/b.go:12:5) sub/../a.go:3:text", []string{abs + " file 12 5", in("a.go") + " file 3 0"}},
		{abs + ":7 missing.go sub/missing.go:3 " + slashed, []string{abs + " file 7 0", in("a.go") + " file 0 0"}},
		{`open "with space/c d.txt":4 or 'with space'.`, []string{in("with space/c d.txt") + " file 4 0", in("with space") + " dir 0 0"}},
		{"~/h.txt:2 ~/missing", []string{filepath.Join(home, "h.txt") + " file 2 0"}},
		{"\x1b]8;;" + link + "#L8\x1b\\shown\x1b]8;;\x1b\\ \x1b]8;;file://server.invalid/a.go\x1b\\a.go\x1b]8;;\x1b\\",
			[]string{in("with space/c d.txt") + " file 8 0"}},
		{"nothing here", nil},
	} {
		term.print(t, "\x1b[H\x1b[2J"+tc.text+"\r\nend")
		term.print(t, "") // taken before this returns
		var got []string
		for _, p := range c.paths(pane).Paths {
			got = append(got, pathLine(p))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q:\ngot  %q\nwant %q", tc.text, got, tc.want)
		}
	}
	if runtime.GOOS == "windows" {
		term.print(t, "\x1b[H\x1b[2J"+`sub\b.go:12 C:sub`)
		term.print(t, "")
		if got := c.paths(pane).Paths; len(got) != 1 || pathLine(got[0]) != abs+" file 12 0" {
			t.Errorf("got %+v", got)
		}
	}
	c.wantCode(api.CodeNotFound, api.MethodPanePaths, api.Target{ID: "pn_missing"})
}

// What is told belongs to the frame with that revision, cell by cell.
func TestPathsMatchTheScreen(t *testing.T) {
	name := "見本/" + strings.Repeat("long", 30) + ".go"
	dir := folderWith(t, name)
	_, c, term, pane := pathPane(t, dir, nil)
	term.print(t, "\x1b[3;1H見 "+name+":12 end")
	c.waitScreen(pane, "end")
	got := c.paths(pane)
	if len(got.Paths) != 1 || got.Paths[0].Line != 12 || len(got.Paths[0].Spans) != 2 {
		t.Fatalf("got %+v", got)
	}
	var text strings.Builder
	testutil.WaitFor(t, deadline, "the frame", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		s := c.views[pane].Screen()
		if s.Revision != got.Revision {
			return false
		}
		for _, span := range got.Paths[0].Spans {
			for col := span.Start; col <= span.End; col++ {
				text.WriteString(s.Cells[span.Row*int(s.Cols)+col].Text)
			}
		}
		return true
	})
	if text.String() != name+":12" {
		t.Errorf("the cells hold %q", text.String())
	}
}

func TestPathsFollowTheFolder(t *testing.T) {
	one, two := folderWith(t, "a", "only"), folderWith(t, "a/")
	_, c, term, pane := pathPane(t, one, nil)
	term.print(t, "a only")
	term.print(t, "")
	if got := c.paths(pane).Paths; len(got) != 2 || pathLine(got[0]) != filepath.Join(one, "a")+" file 0 0" {
		t.Errorf("got %+v", got)
	}
	term.setDir(two)
	if got := c.paths(pane).Paths; len(got) != 1 || pathLine(got[0]) != filepath.Join(two, "a")+" dir 0 0" {
		t.Errorf("after a change of folder got %+v", got)
	}
}

func TestPathsOfAFullScreen(t *testing.T) {
	_, c, term, pane := pathPane(t, t.TempDir(), func(string) (fs.FileInfo, error) { return fakeInfo{fs.ModeDir}, nil })
	c.must(api.MethodClientResize, api.Size{Cols: 300, Rows: 100}, nil)
	testutil.WaitFor(t, deadline, "the size", func() bool {
		term.mu.Lock()
		defer term.mu.Unlock()
		return term.size.Cols > 200 && term.size.Rows > 80
	})
	for range 100 { // far more than are looked up
		term.print(t, strings.Repeat("a ", 100))
	}
	term.print(t, "")
	var out api.PanePaths
	testutil.WaitFor(t, deadline, "an answer", func() bool { // without any if the machine is too busy
		out = api.PanePaths{}
		c.must(api.MethodPanePaths, api.Target{ID: pane}, &out)
		return len(out.Paths) > 0
	})
	if !out.Partial || len(out.Paths) > maxPathCandidates {
		t.Errorf("%d paths, partial %v", len(out.Paths), out.Partial)
	}
}

// While the program draws, what clients show is older than the emulator.
func TestPathsOfAScreenBeingDrawn(t *testing.T) {
	_, c, term, pane := pathPane(t, folderWith(t, "a"), nil)
	term.print(t, "a")
	c.waitScreen(pane, "a")
	before := c.paths(pane)
	term.print(t, "\x1b[?2026h\x1b[5;1Ha")
	term.print(t, "")
	var out api.PanePaths
	c.must(api.MethodPanePaths, api.Target{ID: pane}, &out)
	// A slow machine may be past the time a program may take to draw.
	if out.Partial && (len(out.Paths) > 0 || out.Revision != before.Revision) {
		t.Errorf("got %+v, before %+v", out, before)
	}
	term.print(t, "\x1b[?2026l")
	term.print(t, "")
	if got := c.paths(pane); len(got.Paths) != 2 || got.Revision <= before.Revision {
		t.Errorf("got %+v, before %+v", got, before)
	}
}

// A file system that never answers holds up neither the connection, the output
// nor the end of the server, and requests do not pile up on it.
func TestPathsOnAFileSystemThatHangs(t *testing.T) {
	var hanging atomic.Int64
	free := make(chan struct{})
	t.Cleanup(func() { close(free) }) // after the server has stopped
	s, c, term, pane := pathPane(t, folderWith(t, "a"), func(p string) (fs.FileInfo, error) {
		if strings.HasSuffix(p, "hangs") {
			hanging.Add(1)
			<-free
		}
		return os.Lstat(p)
	})
	term.print(t, "a hangs")
	c.waitScreen(pane, "hangs")
	const requests = 30
	answers := make(chan error, requests)
	for range requests {
		go func() {
			var out api.PanePaths
			err := c.call(api.MethodPanePaths, api.Target{ID: pane}, &out)
			if err == nil && (!out.Partial || out.Revision == 0) {
				err = fmt.Errorf("got %+v", out)
			}
			answers <- err
		}()
	}
	testutil.WaitFor(t, deadline, "the file system to be asked", func() bool { return hanging.Load() > 0 })
	c.typeText(pane, "typed")
	term.waitInput(t, "typed")
	term.print(t, " echo")
	c.waitScreen(pane, "hangs echo")
	for range requests {
		select {
		case err := <-answers:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(deadline):
			t.Fatal("no answer")
		}
	}
	if n, running := hanging.Load(), s.pathChecks.Load(); n != 1 || running != 1 {
		t.Errorf("%d lookups hang, %d count", n, running)
	}
	// Another pane is not affected.
	fake := s.opts.Starter.(*fakeStarter)
	other := c.space(api.Launch{}).Pane
	term = fake.next(t)
	c.waitStarted(other)
	term.setDir(folderWith(t, "b"))
	term.print(t, "b")
	term.print(t, "")
	if got := c.paths(other); len(got.Paths) != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestPathsOfTooManyPanes(t *testing.T) {
	s, c, term, pane := pathPane(t, folderWith(t, "a"), nil)
	term.print(t, "a")
	term.print(t, "")
	s.pathChecks.Add(maxPathChecks)
	var out api.PanePaths
	c.must(api.MethodPanePaths, api.Target{ID: pane}, &out)
	if !out.Partial || len(out.Paths) > 0 {
		t.Errorf("got %+v", out)
	}
	s.pathChecks.Add(-maxPathChecks)
	if got := c.paths(pane); len(got.Paths) != 1 {
		t.Errorf("got %+v", got)
	}
}

// Both sides may be older: then nothing is agreed, and the rest works as before.
func TestPathsAreAnnounced(t *testing.T) {
	s, _, _, _ := pathPane(t, t.TempDir(), nil)
	if a := s.connect(proto.CapScreenDelta, proto.CapPanePaths).conn.Agreed(); !a.Has(proto.CapPanePaths) {
		t.Errorf("agreed %+v", a)
	}
	if a := s.connect(proto.CapScreenDelta).conn.Agreed(); !reflect.DeepEqual(a.Capabilities, []string{proto.CapScreenDelta}) {
		t.Errorf("agreed %+v", a)
	}
}
