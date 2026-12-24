package state

import (
	"errors"
	"slices"
	"testing"
)

func at(t *testing.T, s *Session, client ClientID, pane ID) {
	t.Helper()
	v, err := s.View(client)
	mustOK(t, err)
	if v.Pane != pane {
		t.Fatalf("%s is at %s, want %s", client, v.Pane, pane)
	}
}

// twoTabs is a space with a split tab and a second tab, seen by two clients.
func twoTabs(t *testing.T) (s *Session, space, first, second ID) {
	t.Helper()
	s = New()
	space = s.NewSpace("a", "host1")
	mustOK(t, s.Attach("big", 100, 40))
	mustOK(t, s.Attach("small", 60, 20))
	sp, _ := s.FindSpace(space)
	first = sp.Tabs[0].ID
	p, err := s.SplitPane(sp.Tabs[0].PaneIDs()[0], Right, 0)
	mustOK(t, err)
	mustOK(t, s.FocusPane("big", p))
	mustOK(t, s.FocusPane("small", p))
	second, err = s.NewTab(space, "", "")
	mustOK(t, err)
	return s, space, first, second
}

func TestMovePaneIntoATab(t *testing.T) {
	s, _, first, second := twoTabs(t)
	_, from, _ := s.FindTab(first)
	_, to, _ := s.FindTab(second)
	moved, other := from.PaneIDs()[1], to.PaneIDs()[0]
	mustOK(t, s.RenamePane(moved, "logs"))
	mustOK(t, s.MovePane(moved, Move{Tab: second, Side: Down, Ratio: 0.3, Client: "big"}))
	valid(t, s)
	if !slices.Equal(to.PaneIDs(), []ID{other, moved}) || to.Pane(moved).Name != "logs" || len(from.PaneIDs()) != 1 {
		t.Errorf("panes %v and %v", from.PaneIDs(), to.PaneIDs())
	}
	at(t, s, "big", moved)
	at(t, s, "small", from.PaneIDs()[0])
	if to.Cols != 100 || to.Rows != 40 {
		t.Errorf("the tab is %dx%d", to.Cols, to.Rows)
	}
}

func TestMovePaneToANewTabOrSpace(t *testing.T) {
	for name, m := range map[string]func(space ID) Move{
		"new tab":   func(space ID) Move { return Move{Space: space, Name: "n", Client: "big"} },
		"new space": func(ID) Move { return Move{NewSpace: true, Name: "n", TabName: "m", Client: "big"} },
	} {
		t.Run(name, func(t *testing.T) {
			s, space, first, second := twoTabs(t)
			_, to, _ := s.FindTab(second)
			alone := to.PaneIDs()[0]
			mustOK(t, s.FocusPane("small", alone))
			mustOK(t, s.MovePane(alone, m(space)))
			valid(t, s)
			if _, _, err := s.FindTab(second); err == nil {
				t.Error("the empty tab stays")
			}
			sp, tab, err := s.FindPane(alone)
			mustOK(t, err)
			if sp.Host != "host1" || (sp.ID != space) != (name == "new space") || tab.Cols != 100 || tab.Rows != 40 {
				t.Errorf("space %s host %q, %dx%d", sp.ID, sp.Host, tab.Cols, tab.Rows)
			}
			at(t, s, "big", alone)
			if v, _ := s.View("small"); v.Tab != first {
				t.Errorf("the other client is at %s, want %s", v.Tab, first)
			}
		})
	}
}

func TestMovingTheLastPaneRemovesTheSpace(t *testing.T) {
	s := New()
	a, b := s.NewSpace("a", ""), s.NewSpace("b", "")
	mustOK(t, s.Attach("c1", 80, 24))
	mustOK(t, s.Attach("c2", 80, 24))
	spA, _ := s.FindSpace(a)
	pane := spA.Tabs[0].PaneIDs()[0]
	spB, _ := s.FindSpace(b)
	mustOK(t, s.MovePane(pane, Move{Tab: spB.Tabs[0].ID}))
	valid(t, s)
	if len(s.Spaces) != 1 {
		t.Fatalf("%d spaces", len(s.Spaces))
	}
	for _, c := range []ClientID{"c1", "c2"} {
		if v, _ := s.View(c); v.Space != b {
			t.Errorf("%s is in space %s", c, v.Space)
		}
	}
}

func TestMovedPaneLeavesItsWorktreeGroup(t *testing.T) {
	s := New()
	a := s.NewSpace("a", "")
	g, err := s.AddGroup(a, "g", "", "")
	mustOK(t, err)
	tab, err := s.NewTab(a, "", g)
	mustOK(t, err)
	_, tb, _ := s.FindTab(tab)
	pane := tb.PaneIDs()[0]
	mustOK(t, s.MovePane(pane, Move{Space: a}))
	if _, now, _ := s.FindPane(pane); now.Group != g {
		t.Errorf("a new tab of the same space is in group %q", now.Group)
	}
	mustOK(t, s.MovePane(pane, Move{NewSpace: true}))
	valid(t, s)
	if _, now, _ := s.FindPane(pane); now.Group != "" {
		t.Errorf("a new space has group %q", now.Group)
	}
}

func TestRefusedMoveChangesNothing(t *testing.T) {
	s, space, first, second := twoTabs(t)
	_, from, _ := s.FindTab(first)
	_, to, _ := s.FindTab(second)
	p, other := from.PaneIDs()[0], to.PaneIDs()[0]
	zoomed := func(pane ID) func() { return func() { mustOK(t, s.ToggleZoom(pane)) } }
	for name, c := range map[string]struct {
		pane   ID
		m      Move
		zoom   func()
		reason error
	}{
		"no pane":        {"missing", Move{NewSpace: true}, nil, ErrNotFound},
		"no place":       {p, Move{}, nil, ErrInvalid},
		"two places":     {p, Move{Space: space, NewSpace: true}, nil, ErrInvalid},
		"no tab":         {p, Move{Tab: "missing"}, nil, ErrNotFound},
		"no space":       {p, Move{Space: "missing"}, nil, ErrNotFound},
		"no client":      {p, Move{NewSpace: true, Client: "missing"}, nil, ErrNotFound},
		"same tab":       {p, Move{Tab: first}, nil, ErrInvalid},
		"pane elsewhere": {p, Move{Tab: second, Target: p}, nil, ErrNotFound},
		"bad side":       {p, Move{Tab: second, Side: 9}, nil, ErrInvalid},
		"side nowhere":   {p, Move{NewSpace: true, Side: Left}, nil, ErrInvalid},
		"zoomed source":  {p, Move{Tab: second}, zoomed(p), ErrInvalid},
		"zoomed target":  {p, Move{Tab: second}, zoomed(other), ErrInvalid},
	} {
		if c.zoom != nil {
			c.zoom()
		}
		seq := s.EventSeq
		if err := s.MovePane(c.pane, c.m); !errors.Is(err, c.reason) {
			t.Errorf("%s: %v", name, err)
		}
		if s.EventSeq != seq {
			t.Errorf("%s: changed the session", name)
		}
		if c.zoom != nil {
			c.zoom()
		}
		valid(t, s)
	}
}

func TestFocusLastGoesBackAndForthAcrossSpaces(t *testing.T) {
	s := New()
	a, b := s.NewSpace("a", ""), s.NewSpace("b", "")
	mustOK(t, s.Attach("c1", 80, 24))
	spA, _ := s.FindSpace(a)
	spB, _ := s.FindSpace(b)
	first, second := spA.Tabs[0].PaneIDs()[0], spB.Tabs[0].PaneIDs()[0]
	mustOK(t, s.FocusPane("c1", first))
	mustOK(t, s.FocusPane("c1", second))
	for _, want := range []ID{first, second, first} {
		mustOK(t, s.FocusLast("c1"))
		at(t, s, "c1", want)
	}
	// Moving the focused pane keeps the one before.
	mustOK(t, s.MovePane(first, Move{NewSpace: true, Client: "c1"}))
	mustOK(t, s.FocusLast("c1"))
	at(t, s, "c1", second)
	mustOK(t, s.ClosePane(first))
	mustOK(t, s.FocusLast("c1"))
	at(t, s, "c1", second)
	if err := s.FocusLast("missing"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}
