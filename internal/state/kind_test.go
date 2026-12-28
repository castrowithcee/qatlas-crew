package state

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// withFiles is a space with a terminal, a client at it, and a tab with files of the space.
func withFiles(t *testing.T) (s *Session, sp *Space, files *Tab) {
	t.Helper()
	s = New()
	sp, err := s.FindSpace(s.NewSpace("work", ""))
	mustOK(t, err)
	mustOK(t, s.Attach("c1", 100, 40))
	id, err := s.NewTabOf(Content{Kind: KindFiles, Dir: "/work"}, sp.ID, "", "", "")
	mustOK(t, err)
	_, files, err = s.FindTab(id)
	mustOK(t, err)
	valid(t, s)
	return s, sp, files
}

func TestOneTabOfAKindForEachFolder(t *testing.T) {
	s, sp, files := withFiles(t)
	group, err := s.AddGroup(sp.ID, "tree", "/tree", "b")
	mustOK(t, err)
	if _, err := s.NewTabOf(Content{Kind: KindFiles, Dir: "/tree"}, sp.ID, "", "", group); err != nil {
		t.Fatal(err)
	}
	git, err := s.NewTabOf(Content{Kind: KindGit, Dir: "/work"}, sp.ID, "", "", "")
	mustOK(t, err)
	valid(t, s)
	other := s.NewSpace("", "")
	stack, seq := s.Spaces[1].Root.Stack, s.EventSeq
	for _, g := range []ID{"", group} {
		if _, err := s.NewTabOf(Content{Kind: KindFiles, Dir: "/work"}, sp.ID, "", "", g); !errors.Is(err, ErrInvalid) {
			t.Errorf("a second tab in group %q: %v", g, err)
		}
	}
	for _, kind := range []Kind{KindTerminal, "other"} {
		if _, err := s.NewTabOf(Content{Kind: kind, Dir: "/work"}, sp.ID, "", "", ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("a tab of kind %q: %v", kind, err)
		}
	}
	if sp.Showing(KindFiles, "") != files || sp.Showing(KindGit, "").ID != git || sp.Showing(KindGit, group) != nil {
		t.Error("the wrong tab shows them")
	}
	for _, at := range []struct{ dir, group ID }{{"/work", ""}, {"/tree", group}} {
		diff, err := s.NewTabOf(Content{Kind: KindDiff, Dir: string(at.dir)}, sp.ID, "", "", at.group)
		mustOK(t, err)
		if _, err := s.NewTabOf(Content{Kind: KindDiff, Dir: string(at.dir)}, sp.ID, "", "", at.group); !errors.Is(err, ErrInvalid) {
			t.Errorf("a second tab for diffs in group %q: %v", at.group, err)
		}
		mustOK(t, s.CloseTab(diff))
	}
	seq = s.EventSeq
	// It belongs to its folder.
	for _, err := range []error{
		s.SetTabGroup(files.ID, group), s.MoveTab(files.ID, other, 0), s.MoveTabTo(files.ID, stack, 0),
		s.MoveTabBeside(files.ID, stack, Right, 0),
	} {
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("moved away: %v", err)
		}
	}
	if s.EventSeq != seq {
		t.Errorf("a refusal made %d events", s.EventSeq-seq)
	}
	mustOK(t, s.RemoveGroup(sp.ID, group))
	if len(sp.Tabs) != 3 {
		t.Errorf("%d tabs are left", len(sp.Tabs))
	}
	valid(t, s)
}

func TestTabWithoutATerminalHasNoPane(t *testing.T) {
	s, sp, files := withFiles(t)
	home := sp.Tabs[0]
	mustOK(t, s.SelectTab("c1", files.ID))
	if v, _ := s.View("c1"); v.Tab != files.ID || v.Pane != "" {
		t.Errorf("view %+v", v)
	}
	// What needs a terminal takes the one used before, or says why it does not work.
	if got := s.LastPane("c1", sp.ID); got != home.Pane.ID || sp.HomeTab() != home {
		t.Errorf("last pane %q", got)
	}
	short, err := s.Resolve("w1:p2")
	mustOK(t, err)
	if s.Short(files.ID) != "w1:t2" || short != files.ID {
		t.Errorf("short forms %q and %q", s.Short(files.ID), short)
	}
	_, err = s.SplitPane(files.ID, Right, 0)
	for _, err := range []error{err, s.ClosePane(files.ID), s.RenamePane(short, "x"), s.NameAgent(short, "x"),
		s.NotePane(files.ID, EvPaneUpdated, 0), s.MovePane(files.ID, Move{NewSpace: true}), s.ToggleZoom("c1", files.ID)} {
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "has no terminal") {
			t.Errorf("a pane: %v", err)
		}
	}
	if err := s.ClosePane(""); !errors.Is(err, ErrNotFound) {
		t.Errorf("no pane: %v", err)
	}
}

func TestTabWithoutATerminalIsUsedLikeAnyOther(t *testing.T) {
	s, sp, files := withFiles(t)
	home := sp.Tabs[0].Pane.ID
	at := func(what string, c ClientID) {
		t.Helper()
		valid(t, s)
		if v, _ := s.View(c); v.Tab != files.ID {
			t.Errorf("%s: view %+v", what, v)
		}
	}
	mustOK(t, s.SelectTab("c1", files.ID))
	mustOK(t, s.FocusLast("c1"))
	mustOK(t, s.FocusLast("c1"))
	at("back and forth", "c1")
	mustOK(t, s.MoveTabBeside(files.ID, files.Stack, Right, 0))
	if next, ok, err := s.Neighbor("c1", home, Right); next != files.ID || !ok || err != nil {
		t.Errorf("neighbor %q, %v", next, err)
	}
	mustOK(t, s.ZoomStacks(sp.ID, true))
	mustOK(t, s.RenameTab(files.ID, "mine"))
	at("zoomed", "c1")
	if sp.TabName(files) != "mine" || files.Cols != 100 {
		t.Errorf("tab %+v", files)
	}
	mustOK(t, s.Detach("c1"))
	mustOK(t, s.Attach("c2", 100, 40))
	at("a new client", "c2")
}

func TestLastTabOfASpaceWithoutATerminal(t *testing.T) {
	s, sp, files := withFiles(t)
	home := sp.Tabs[0].Pane.ID
	mustOK(t, s.ClosePane(home)) // its program has ended
	valid(t, s)
	if len(sp.Tabs) != 1 || s.LastPane("c1", sp.ID) != "" || sp.HomeTab() != files || s.LastSpace("c1") != sp.ID {
		t.Errorf("tabs %+v", sp.Tabs)
	}
	mustOK(t, s.CloseTab(files.ID))
	valid(t, s)
	if len(s.Spaces) != 0 {
		t.Error("the space is left")
	}
	events, _ := s.EventsSince(0)
	for _, e := range events {
		if strings.HasPrefix(e.Kind, "pane.") && e.Pane != home || e.Kind == EvClientFocus && e.Pane == "" {
			t.Errorf("event %+v", e)
		}
	}
}

func TestSpaceOfATabWithoutATerminal(t *testing.T) {
	s := New()
	space, tab, err := s.NewSpaceOf(Content{Kind: KindGit, Dir: "/work"}, "")
	mustOK(t, err)
	if sp, _ := s.FindSpace(space); len(sp.Tabs) != 1 || sp.Tabs[0].ID != tab || sp.Tabs[0].Kind != KindGit {
		t.Errorf("tabs %+v", sp.Tabs)
	}
	if _, _, err := s.NewSpaceOf(Content{Kind: KindTerminal, Dir: "/work"}, ""); !errors.Is(err, ErrInvalid) || len(s.Spaces) != 1 {
		t.Errorf("a terminal: %v", err)
	}
	valid(t, s)
}

func TestSavedTabWithoutATerminal(t *testing.T) {
	s, sp, files := withFiles(t)
	mustOK(t, s.SelectTab("c1", files.ID))
	data, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	// A client that does not know kinds needs a pane with an ID in every tab.
	if want := `"root":{"pane":{"id":"` + string(files.ID) + `"}}`; !strings.Contains(string(data), want) {
		t.Errorf("no %s in %s", want, data)
	}
	var saved Saved
	mustOK(t, json.Unmarshal(data, &saved))
	mustOK(t, saved.Check())
	got := saved.Session.Spaces[0].Tabs[1]
	if got.Kind != KindFiles || got.Dir != "/work" || got.Pane != (Pane{}) || got.Stack != sp.Root.Stack {
		t.Errorf("restored %+v", got)
	}
	mustOK(t, saved.Session.Attach("c1", 100, 40))
	if v, _ := saved.Session.View("c1"); v.Tab != files.ID {
		t.Errorf("restored view %+v", v)
	}
	for what, change := range map[string]func(string) string{
		"unknown kind": func(s string) string { return strings.Replace(s, `"kind":"files"`, `"kind":"other"`, 1) },
		"no folder":    func(s string) string { return strings.Replace(s, `"dir":"/work",`, ``, 1) },
		"twice": func(s string) string {
			return strings.Replace(s, `"tabs":[{"id":"tb_`, `"tabs":[{"kind":"files","dir":"/work","id":"tb_`, 1)
		},
	} {
		var bad Saved
		mustOK(t, json.Unmarshal([]byte(change(string(data))), &bad))
		if bad.Check() == nil {
			t.Errorf("%s was taken", what)
		}
	}
}

func TestOneTabForEachFile(t *testing.T) {
	s, sp, _ := withFiles(t)
	group, err := s.AddGroup(sp.ID, "tree", "/tree", "b")
	mustOK(t, err)
	file := func(dir, path string) Content { return Content{Kind: KindFile, Dir: dir, Path: path} }
	first, err := s.NewTabOf(file("/work", "cmd/main.go"), sp.ID, "", "", "")
	mustOK(t, err)
	for _, of := range []struct {
		c     Content
		group ID
	}{{file("/work", "main.go"), ""}, {file("/work", "cmd/main.go"), group}, {file("/", "etc/hosts"), ""}} {
		if _, err := s.NewTabOf(of.c, sp.ID, "", "", of.group); err != nil {
			t.Errorf("%+v: %v", of, err)
		}
	}
	valid(t, s)
	for _, c := range []Content{file("/work", "cmd/main.go"), file("/work/cmd", "main.go"), file("/work", ""), file("", "a"),
		{Kind: KindGit, Dir: "/work", Path: "a"}} {
		if _, err := s.NewTabOf(c, sp.ID, "", "", ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	tab := sp.ShowingSame(file("/", "work/cmd/main.go"), "")
	if tab == nil || tab.ID != first || sp.TabName(tab) != "main.go" {
		t.Errorf("found %+v", tab)
	}

	if a, b := file(`C:\work`, "cmd/a.go"), file(`C:\work\cmd`, "a.go"); a.Same() != b.Same() || a.File() != `C:\work\cmd\a.go` {
		t.Errorf("%q and %q", a.File(), b.File())
	}

	data, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	var saved Saved
	mustOK(t, json.Unmarshal(data, &saved))
	mustOK(t, saved.Check())
	if got := saved.Session.Spaces[0].ShowingSame(file("/work", "cmd/main.go"), ""); got == nil || got.ID != first {
		t.Errorf("restored %+v", got)
	}
	var bad Saved
	mustOK(t, json.Unmarshal([]byte(strings.Replace(string(data), `"path":"cmd/main.go",`, "", 1)), &bad))
	if bad.Check() == nil {
		t.Error("a file without a path was taken")
	}

	// Its folder may be another one, so it stands for that of the space last.
	mustOK(t, s.CloseTab(sp.Tabs[0].ID))
	if home := sp.HomeTab(); home.Kind != KindFiles {
		t.Errorf("home %+v", home)
	}
	mustOK(t, s.CloseTab(sp.Showing(KindFiles, "").ID))
	if home := sp.HomeTab(); home.ID != first {
		t.Errorf("home %+v", home)
	}
}
