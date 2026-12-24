package server

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// tabPlace is what the user sees of a tab: its layout, the zoom and the focus.
type tabPlace struct {
	tiles  []state.Tile
	zoomed state.ID
	focus  state.ID
	panes  int
}

func (s *testServer) place(c *testClient, pane state.ID) tabPlace {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	_, tab, err := s.session.FindPane(pane)
	if err != nil {
		s.t.Fatal(err)
	}
	focus := state.ID("")
	for id := range s.focused() {
		focus = id
	}
	return tabPlace{tab.Layout(), tab.Zoomed, focus, len(tab.PaneIDs())}
}

func (a tabPlace) same(b tabPlace) bool {
	return slices.Equal(a.tiles, b.tiles) && a.zoomed == b.zoomed && a.focus == b.focus && a.panes == b.panes
}

func useEditor(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(self, " ") {
		t.Skip("the test program has a space in its path")
	}
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", self)
	return self
}

func (c *testClient) editScrollback(pane state.ID) (out api.ScrollbackEditing) {
	c.t.Helper()
	c.must(api.MethodPaneEditScrollback, api.PaneScrollback{Pane: pane, Focus: true}, &out)
	if out.Pane == "" {
		c.t.Fatalf("no editor: %+v", out)
	}
	return out
}

func waitGone(t *testing.T, file string) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the file to go", func() bool {
		_, err := os.Stat(file)
		return os.IsNotExist(err)
	})
}

func TestScrollbackInTheEditor(t *testing.T) {
	self := useEditor(t)
	for name, zoomed := range map[string]bool{"split": false, "zoomed": true} {
		t.Run(name, func(t *testing.T) {
			s, fake, c, term, pane := onePane(t)
			term.print(t, "kept output\r\n")
			c.waitScreen(pane, "kept output")
			var beside api.Created
			c.must(api.MethodPaneSplit, api.PaneSplit{Pane: pane, Direction: api.Down, Ratio: 0.3}, &beside)
			fake.next(t)
			if zoomed {
				c.must(api.MethodPaneZoom, api.Target{ID: pane}, nil)
			}
			before := s.place(c, pane)

			made := c.editScrollback(pane)
			editor := fake.next(t)
			command := editor.opts.Command
			if len(command) != 2 || command[0] != self || !filepath.IsAbs(command[1]) {
				t.Fatalf("command %q", command)
			}
			if b, err := os.ReadFile(command[1]); err != nil || !strings.HasPrefix(string(b), "kept output") {
				t.Errorf("%q %v", b, err)
			}
			if st, err := os.Stat(command[1]); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
				t.Errorf("the file is open to others: %v %v", st, err)
			}
			if now := s.place(c, pane); now.zoomed != made.Pane || now.focus != made.Pane {
				t.Errorf("the editor does not fill the tab: %+v", now)
			}
			editor.exit(pty.Result{})
			waitGone(t, command[1])
			testutil.WaitFor(t, deadline, "the editor to go", func() bool { return len(c.state().Panes) == 2 })
			if now := s.place(c, pane); !now.same(before) {
				t.Errorf("before %+v, after %+v", before, now)
			}
		})
	}
}

func TestScrollbackEditorStartsInTheFolderOfThePane(t *testing.T) {
	useEditor(t)
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	dir := t.TempDir()
	made := c.space(api.Launch{Dir: dir})
	fake.next(t)
	c.editScrollback(made.Pane)
	if got := fake.next(t).opts.Dir; got != dir {
		t.Errorf("started in %q, want %q", got, dir)
	}
}

func TestScrollbackEditorFallback(t *testing.T) {
	dir, name := t.TempDir(), "vi"
	if runtime.GOOS == "windows" {
		name = "notepad.exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, set := range []string{"", " "} {
		got, reason := scrollbackEditor(func(n string) string {
			return map[string]string{"PATH": dir, "EDITOR": set}[n]
		}, runtime.GOOS)
		if reason != "" || len(got) != 1 || !strings.EqualFold(filepath.Base(got[0]), name) {
			t.Errorf("%q: %q %q", set, got, reason)
		}
	}
}

func TestScrollbackEditorOutlivesTheServer(t *testing.T) {
	useEditor(t)
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t)
	before := s.place(c, made.Pane)
	c.editScrollback(made.Pane)
	editor := fake.next(t)
	file := editor.opts.Command[1]
	s.leave()
	orphan := filepath.Join(filepath.Dir(file), "scrollback-orphan.txt")
	swap := filepath.Join(filepath.Dir(file), "."+filepath.Base(file)+".swp")
	for _, f := range []string{orphan, swap} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	s = h.server()
	c, _ = s.attach(80, 24)
	if len(c.state().Panes) != 2 {
		t.Fatalf("panes %+v", c.state().Panes)
	}
	for _, f := range []string{file, swap} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("a file of the running editor is gone: %v", err)
		}
	}
	waitGone(t, orphan)
	editor.exit(pty.Result{})
	waitGone(t, file)
	testutil.WaitFor(t, deadline, "the editor to go", func() bool { return len(c.state().Panes) == 1 })
	if now := s.place(c, made.Pane); !now.same(before) {
		t.Errorf("before %+v, after %+v", before, now)
	}
}

func TestScrollbackEditorIsNotStartedAgain(t *testing.T) {
	useEditor(t)
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t)
	before := s.place(c, made.Pane)
	c.editScrollback(made.Pane)
	file := fake.next(t).opts.Command[1]
	s.stop() // ends the holder too
	waitGone(t, file)

	next := startHolder(t, fake, 0)
	next.dir = h.dir
	s = next.server()
	c, _ = s.attach(80, 24)
	fake.next(t) // the shell
	testutil.WaitFor(t, deadline, "the editor to go", func() bool { return len(c.state().Panes) == 1 })
	if now := s.place(c, made.Pane); !now.same(before) {
		t.Errorf("before %+v, after %+v", before, now)
	}
	if len(fake.started) > 0 {
		t.Error("the editor was started again")
	}
}
