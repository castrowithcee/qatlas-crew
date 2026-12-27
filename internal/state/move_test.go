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

// twoTabs is a space with two tabs in its first stack and one in a second stack on
// the right, seen by two clients.
func twoTabs(t *testing.T) (s *Session, sp *Space, first, second, beside *Tab) {
	t.Helper()
	s = New()
	sp, err := s.FindSpace(s.NewSpace("a", "host1"))
	mustOK(t, err)
	mustOK(t, s.Attach("big", 100, 40))
	mustOK(t, s.Attach("small", 60, 20))
	first = sp.Tabs[0]
	id, err := s.NewTab(sp.ID, "", "")
	mustOK(t, err)
	_, second, _ = s.FindTab(id)
	pane, err := s.SplitPane(first.PaneIDs()[0], Right, 0)
	mustOK(t, err)
	_, beside, _ = s.FindPane(pane)
	return s, sp, first, second, beside
}

func TestMovePaneToATab(t *testing.T) {
	for name, c := range map[string]struct {
		m    Move
		want func(s *Session, first, second, beside *Tab) bool
	}{
		"into its stack": {Move{}, func(s *Session, first, second, beside *Tab) bool {
			return len(s.Spaces[0].Stacks()) == 1 && slices.Equal(tabIDs(s.Spaces[0].Tabs), []ID{first.ID, beside.ID, second.ID})
		}},
		"below it": {Move{Side: Down, Ratio: 0.25}, func(s *Session, first, _, beside *Tab) bool {
			return beside.Stack != first.Stack && beside.Cols == 100 && beside.Rows == 9 && first.Rows == 30
		}},
		"with a ratio alone": {Move{Ratio: 0.25}, func(s *Session, first, _, beside *Tab) bool {
			return beside.Stack != first.Stack && beside.Cols > first.Cols && beside.Rows == 40
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, first, second, beside := twoTabs(t)
			pane, id := beside.PaneIDs()[0], beside.ID
			mustOK(t, s.RenameTab(id, "logs"))
			mustOK(t, s.FocusPane("small", second.PaneIDs()[0]))
			c.m.Tab, c.m.Client, c.m.Target = first.ID, "big", first.PaneIDs()[0]
			mustOK(t, s.MovePane(pane, c.m))
			valid(t, s)
			if _, now, err := s.FindPane(pane); err != nil || now.ID != id || now.Name != "logs" || !c.want(s, first, second, beside) {
				t.Errorf("tabs %v, moved %+v, first %+v, %v", tabIDs(s.Spaces[0].Tabs), now, first, err)
			}
			at(t, s, "big", pane)
			at(t, s, "small", second.PaneIDs()[0])
		})
	}
}

func TestMovePaneToASpace(t *testing.T) {
	s, sp, first, second, beside := twoTabs(t)
	other, err := s.FindSpace(s.NewSpace("b", ""))
	mustOK(t, err)
	pane, id := beside.PaneIDs()[0], beside.ID
	mustOK(t, s.SelectTab("small", first.ID))

	// Out of a stack of its own, to the others.
	mustOK(t, s.MovePane(pane, Move{Space: sp.ID, Name: "n"}))
	valid(t, s)
	if len(sp.Stacks()) != 1 || !slices.Equal(tabIDs(sp.Tabs), []ID{first.ID, second.ID, id}) || beside.Name != "n" {
		t.Errorf("tabs %v, %+v", tabIDs(sp.Tabs), beside)
	}
	mustOK(t, s.MovePane(first.PaneIDs()[0], Move{Space: sp.ID}))
	if !slices.Equal(tabIDs(sp.Tabs), []ID{second.ID, id, first.ID}) {
		t.Errorf("tabs %v", tabIDs(sp.Tabs))
	}
	mustOK(t, s.MovePane(pane, Move{Space: other.ID}))
	valid(t, s)
	if !slices.Equal(tabIDs(other.Tabs), []ID{other.Tabs[0].ID, id}) || beside.Name != "n" {
		t.Errorf("tabs %v, %+v", tabIDs(other.Tabs), beside)
	}

	mustOK(t, s.SelectTab("big", second.ID))
	mustOK(t, s.MovePane(second.PaneIDs()[0], Move{NewSpace: true, Name: "c", TabName: "m", Client: "big"}))
	valid(t, s)
	made, tab, err := s.FindTab(second.ID)
	mustOK(t, err)
	if made.Host != "host1" || made.Name != "c" || tab.Name != "m" || tab.Cols != 100 || tab.Rows != 40 || len(sp.Tabs) != 1 {
		t.Errorf("space %+v, tab %+v", made, tab)
	}
	at(t, s, "big", second.PaneIDs()[0])
	at(t, s, "small", first.PaneIDs()[0])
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
	s, sp, first, second, _ := twoTabs(t)
	p, space := first.PaneIDs()[0], sp.ID
	for name, c := range map[string]struct {
		pane   ID
		m      Move
		reason error
	}{
		"no pane":        {"missing", Move{NewSpace: true}, ErrNotFound},
		"no place":       {p, Move{}, ErrInvalid},
		"two places":     {p, Move{Space: space, NewSpace: true}, ErrInvalid},
		"no tab":         {p, Move{Tab: "missing"}, ErrNotFound},
		"no space":       {p, Move{Space: "missing"}, ErrNotFound},
		"no client":      {p, Move{NewSpace: true, Client: "missing"}, ErrNotFound},
		"same tab":       {p, Move{Tab: first.ID}, ErrInvalid},
		"pane elsewhere": {p, Move{Tab: second.ID, Target: p}, ErrNotFound},
		"bad side":       {p, Move{Tab: second.ID, Side: 9}, ErrInvalid},
		"side nowhere":   {p, Move{NewSpace: true, Side: Left}, ErrInvalid},
		"name in a tab":  {p, Move{Tab: second.ID, Name: "n"}, ErrInvalid},
	} {
		seq := s.EventSeq
		if err := s.MovePane(c.pane, c.m); !errors.Is(err, c.reason) {
			t.Errorf("%s: %v", name, err)
		}
		if s.EventSeq != seq {
			t.Errorf("%s: changed the session", name)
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
