package state

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// mirrored is a space "here" with a terminal, one "there" with another one, and a mirror of
// that here. c1 is at the mirror, c2 at the terminal itself.
func mirrored(t *testing.T) (s *Session, here, there *Space, agent, mirror *Tab) {
	t.Helper()
	s = New()
	here, err := s.FindSpace(s.NewSpace("here", ""))
	mustOK(t, err)
	there, err = s.FindSpace(s.NewSpace("there", ""))
	mustOK(t, err)
	agent = there.Tabs[0]
	id, err := s.NewTabOf(Content{Kind: KindMirror, Of: agent.Pane.ID}, here.ID, "", "", "")
	mustOK(t, err)
	_, mirror, err = s.FindTab(id)
	mustOK(t, err)
	mustOK(t, s.Attach("c1", 60, 20))
	mustOK(t, s.Attach("c2", 120, 40))
	mustOK(t, s.SelectTab("c2", agent.ID))
	mustOK(t, s.SelectTab("c1", mirror.ID))
	valid(t, s)
	return s, here, there, agent, mirror
}

func TestMirrorShowsATerminalOfAnotherSpace(t *testing.T) {
	s, here, there, agent, mirror := mirrored(t)
	if v, _ := s.View("c1"); v.Space != here.ID || v.Tab != mirror.ID || v.Pane != agent.Pane.ID {
		t.Errorf("view %+v", v)
	}
	if sp, home, err := s.FindPane(agent.Pane.ID); err != nil || sp != there || home != agent || mirror.Pane != (Pane{}) {
		t.Errorf("the pane is in %+v, the mirror has %+v", home, mirror.Pane)
	}
	if s.LastPane("c1", here.ID) != here.Tabs[0].Pane.ID || s.LastSpace("c1") != here.ID || here.HomeTab() != here.Tabs[0] {
		t.Errorf("last pane %q", s.LastPane("c1", here.ID))
	}
	mustOK(t, s.RenameSpace(there.ID, "far"))
	if name := s.TabName(here, mirror); name != "far" {
		t.Errorf("called %q", name)
	}
}

func TestWhatIsNotMirrored(t *testing.T) {
	s, here, there, agent, mirror := mirrored(t)
	files, err := s.NewTabOf(Content{Kind: KindFiles, Dir: "/work"}, there.ID, "", "", "")
	mustOK(t, err)
	group, err := s.AddGroup(here.ID, "tree", "/tree", "b")
	mustOK(t, err)
	seq := s.EventSeq
	for what, of := range map[string]struct{ pane, space, group ID }{
		"once more":  {agent.Pane.ID, here.ID, ""},
		"its own":    {here.Tabs[0].Pane.ID, here.ID, ""},
		"no pane":    {"", here.ID, ""},
		"no folder":  {files, here.ID, ""},
		"a mirror":   {mirror.ID, there.ID, ""},
		"a worktree": {here.Tabs[0].Pane.ID, here.ID, group},
	} {
		if _, err := s.NewTabOf(Content{Kind: KindMirror, Of: of.pane}, of.space, "", "", of.group); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := s.NewTabOf(Content{Kind: KindMirror, Of: "pn_none"}, here.ID, "", "", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("a pane that is none: %v", err)
	}
	if err := s.ClosePane(mirror.ID); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "mirrors pane") {
		t.Errorf("closing its pane: %v", err)
	}
	if _, _, err := s.NewSpaceOf(Content{Kind: KindMirror, Of: agent.Pane.ID}, ""); err == nil || s.SetTabGroup(mirror.ID, group) == nil || s.EventSeq != seq {
		t.Errorf("refusals made %d events", s.EventSeq-seq)
	}
}

func TestClosingAMirrorLeavesTheTerminal(t *testing.T) {
	for what, end := range map[string]func(s *Session, here *Space, mirror *Tab) error{
		"tab":   func(s *Session, _ *Space, mirror *Tab) error { return s.CloseTab(mirror.ID) },
		"space": func(s *Session, here *Space, _ *Tab) error { return s.CloseSpace(here.ID) },
		"stack": func(s *Session, here *Space, mirror *Tab) error {
			return errors.Join(s.MoveTabBeside(mirror.ID, mirror.Stack, Left, 0), s.CloseTab(mirror.ID))
		},
	} {
		s, here, _, agent, mirror := mirrored(t)
		mustOK(t, end(s, here, mirror))
		valid(t, s)
		if _, _, err := s.FindPane(agent.Pane.ID); err != nil || s.SizeTab(agent) != agent || len(here.Stacks()) != 1 {
			t.Errorf("%s: %v, size from %q", what, err, agent.Pane.Place)
		}
		events, _ := s.EventsSince(0)
		if slices.ContainsFunc(events, func(e Event) bool { return e.Kind == EvPaneClosed }) {
			t.Errorf("%s closed a pane", what)
		}
	}
}

func TestMirrorsEndWithTheTerminal(t *testing.T) {
	for what, end := range map[string]func(s *Session, agent *Tab, there *Space) error{
		"program": func(s *Session, agent *Tab, _ *Space) error { return s.ClosePane(agent.Pane.ID) },
		"space":   func(s *Session, _ *Tab, there *Space) error { return s.CloseSpace(there.ID) },
	} {
		s, here, there, agent, mirror := mirrored(t)
		home := here.Tabs[0]
		mustOK(t, s.MoveTabBeside(mirror.ID, mirror.Stack, Right, 0))
		mustOK(t, end(s, agent, there))
		valid(t, s)
		if len(s.Spaces) != 1 || len(here.Tabs) != 1 || len(here.Stacks()) != 1 || home.Cols != 60 {
			t.Errorf("%s: left %+v, %+v", what, here.Stacks(), here.Tabs)
		}
		if v, _ := s.View("c1"); v.Tab != home.ID {
			t.Errorf("%s: view %+v", what, v)
		}
	}
}

// Like one with only files, a space with only mirrors stays until the last one goes.
func TestSpaceWithOnlyMirrors(t *testing.T) {
	s, here, there, agent, mirror := mirrored(t)
	mustOK(t, s.CloseTab(here.Tabs[0].ID))
	valid(t, s)
	if len(here.Tabs) != 1 || here.HomeTab() != mirror || s.LastPane("c1", here.ID) != "" {
		t.Fatalf("tabs %+v", here.Tabs)
	}
	if err := s.MoveTab(mirror.ID, s.NewSpace("other", ""), 0); err == nil {
		t.Error("the last tab left its space")
	}
	mustOK(t, s.ClosePane(agent.Pane.ID))
	valid(t, s)
	if len(s.Spaces) != 1 || s.Spaces[0] == here || s.Spaces[0] == there {
		t.Errorf("spaces %+v", s.Spaces)
	}
}

func TestTerminalMovesToWhereItIsMirrored(t *testing.T) {
	for what, move := range map[string]func(s *Session, agent *Tab, here *Space, stack ID) error{
		"space":  func(s *Session, agent *Tab, here *Space, _ ID) error { return s.MoveTab(agent.ID, here.ID, 0) },
		"stack":  func(s *Session, agent *Tab, _ *Space, stack ID) error { return s.MoveTabTo(agent.ID, stack, 0) },
		"beside": func(s *Session, agent *Tab, _ *Space, stack ID) error { return s.MoveTabBeside(agent.ID, stack, Up, 0) },
		"pane": func(s *Session, agent *Tab, here *Space, _ ID) error {
			return s.MovePane(agent.Pane.ID, Move{Space: here.ID})
		},
	} {
		s, here, there, agent, mirror := mirrored(t)
		_, err := s.NewTab(there.ID, "", "") // the last tab cannot leave
		mustOK(t, err)
		third, err := s.FindSpace(s.NewSpace("third", ""))
		mustOK(t, err)
		far, err := s.NewTabOf(Content{Kind: KindMirror, Of: agent.Pane.ID}, third.ID, "", "", "")
		mustOK(t, err)
		mustOK(t, s.MoveTabBeside(mirror.ID, mirror.Stack, Right, 0))
		mustOK(t, move(s, agent, here, mirror.Stack))
		valid(t, s)
		if here.ShowingPane(agent.Pane.ID) != agent || len(here.Tabs) != 2 || len(here.Stacks()) > 2 {
			t.Errorf("%s: tabs %+v", what, here.Tabs)
		}
		if v, _ := s.View("c1"); v.Tab != agent.ID {
			t.Errorf("%s: who saw the mirror is at %+v", what, v)
		}
		if _, m, err := s.FindTab(far); err != nil || s.TabName(third, m) != "here" {
			t.Errorf("%s: the other mirror: %v", what, err)
		}
	}
}

func TestTerminalMovesToItsMirror(t *testing.T) {
	s, here, there, agent, mirror := mirrored(t)
	_, err := s.NewTab(there.ID, "", "")
	mustOK(t, err)
	last, err := s.NewTabIn(mirror.Stack, "", "")
	mustOK(t, err)
	mustOK(t, s.MovePane(agent.Pane.ID, Move{Tab: mirror.ID}))
	valid(t, s)
	if len(here.Tabs) != 3 || here.Tabs[1] != agent || here.Tabs[2].ID != last {
		t.Errorf("tabs %+v", here.Tabs)
	}
}

func TestMirrorMovesLikeAnyTab(t *testing.T) {
	s, here, there, _, mirror := mirrored(t)
	third, err := s.FindSpace(s.NewSpace("third", ""))
	mustOK(t, err)
	if err := s.MoveTab(mirror.ID, there.ID, 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("moved to its terminal: %v", err)
	}
	mustOK(t, s.MoveTabBeside(mirror.ID, third.Root.Stack, Down, 0))
	valid(t, s)
	if v, _ := s.View("c1"); len(here.Tabs) != 1 || v.Space != third.ID || v.Tab != mirror.ID {
		t.Errorf("view %+v", v)
	}
}

func TestSizeFollowsThePlaceUsedLast(t *testing.T) {
	s, here, there, agent, mirror := mirrored(t)
	from := func(what string, want *Tab) {
		t.Helper()
		valid(t, s)
		if got := s.SizeTab(agent); got != want {
			t.Errorf("%s: size from %s, want %s", what, got.ID, want.ID)
		}
	}
	from("selected", mirror)
	mustOK(t, s.SetSize("c2", 100, 30))
	mustOK(t, s.SetOneTab("c2", true))
	from("the other one resized", mirror)
	if agent.Cols != 100 || mirror.Cols != 60 {
		t.Errorf("rooms of %d and %d columns", agent.Cols, mirror.Cols)
	}
	mustOK(t, s.TouchPane("c2", agent.Pane.ID))
	from("typed there", agent)
	mustOK(t, s.SetSize("c1", 50, 20))
	from("resized here", agent)
	mustOK(t, s.TouchPane("c1", here.Tabs[0].Pane.ID)) // not in sight
	from("typed into another pane", agent)
	mustOK(t, s.Touch("c1"))
	from("typed here", mirror)

	// A place that nobody sees any more gives way to one in sight.
	mustOK(t, s.SelectTab("c1", here.Tabs[0].ID))
	from("mirror out of sight", agent)
	mustOK(t, s.SelectTab("c1", mirror.ID))
	mustOK(t, s.Behind("c1"))
	from("client in the background", agent)
	mustOK(t, s.Front("c1"))
	from("only back in sight", agent)
	mustOK(t, s.Touch("c1"))
	mustOK(t, s.Detach("c1"))
	from("client gone", agent)
	mustOK(t, s.Attach("c1", 60, 20))
	mustOK(t, s.SelectTab("c1", mirror.ID))
	mustOK(t, s.Detach("c2"))
	mustOK(t, s.Detach("c1"))
	from("nobody left", mirror)

	// One client with the terminal in sight beside the tab it uses.
	mustOK(t, s.Attach("c1", 60, 20))
	_, err := s.SplitPane(agent.Pane.ID, Right, 0)
	mustOK(t, err)
	mustOK(t, s.SelectTab("c1", there.Tabs[1].ID))
	from("in sight", agent)
}

func TestSavedMirrors(t *testing.T) {
	s, here, there, agent, mirror := mirrored(t)
	pane := agent.Pane.ID
	data, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	load := func(change ...string) *Session {
		t.Helper()
		var saved Saved
		mustOK(t, json.Unmarshal([]byte(strings.NewReplacer(change...).Replace(string(data))), &saved))
		mustOK(t, saved.Check())
		return saved.Session
	}
	got := load()
	if m := got.Spaces[0].ShowingPane(pane); m == nil || m.ID != mirror.ID || got.SizeTab(got.Spaces[1].Tabs[0]) != m {
		t.Errorf("restored %+v", m)
	}
	other := here.Tabs[0].Pane.ID
	for what, r := range map[string]*Session{
		"pane gone": load(`"of":"`+string(pane)+`"`, `"of":"pn_1"`),
		"own space": load(`"of":"`+string(pane)+`"`, `"of":"`+string(other)+`"`),
		"no pane":   load(`"of":"`+string(pane)+`"`, `"of":""`),
	} {
		if len(r.Spaces) != 2 || len(r.Spaces[0].Tabs) != 1 || r.Spaces[1].Tabs[0].Pane.Place != "" {
			t.Errorf("%s: tabs %+v", what, r.Spaces[0].Tabs)
		}
	}
	mustOK(t, s.CloseTab(here.Tabs[0].ID))
	data, err = json.Marshal(Capture(s, nil))
	mustOK(t, err)
	if r := load(`"of":"`+string(pane)+`"`, `"of":"pn_1"`); len(r.Spaces) != 1 || r.Spaces[0].ID != there.ID {
		t.Errorf("a space with nothing left: %+v", r.Spaces)
	}
}

func TestTabsForAnotherFolder(t *testing.T) {
	s, sp, files := withFiles(t)
	away := func(dir string) Content { return Content{Kind: KindFiles, Dir: dir, Away: true} }
	far, err := s.NewTabOf(away("/far"), sp.ID, "", "", "")
	mustOK(t, err)
	_, err = s.NewTabOf(away("/farther"), sp.ID, "", "", "")
	mustOK(t, err)
	valid(t, s)
	if sp.Showing(KindFiles, "") != files || sp.ShowingSame(away("/far"), "").ID != far {
		t.Error("the wrong tab shows them")
	}
	if _, err := s.NewTabOf(away("/far"), sp.ID, "", "", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("a second one: %v", err)
	}
	if _, err := s.NewTabOf(Content{Kind: KindFile, Dir: "/far", Path: "a", Away: true}, sp.ID, "", "", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("a file: %v", err)
	}
	mustOK(t, s.CloseTab(sp.Tabs[0].ID))
	if sp.HomeTab() != files {
		t.Errorf("home %+v", sp.HomeTab())
	}
}
