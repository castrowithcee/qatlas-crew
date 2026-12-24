package state

import "testing"

// covered is a tab of two panes with two clients on different ones.
func covered(t *testing.T) (s *Session, tab *Tab, a, b ID) {
	t.Helper()
	s = New()
	sp, err := s.FindSpace(s.NewSpace("", ""))
	if err != nil {
		t.Fatal(err)
	}
	tab = sp.Tabs[0]
	a = tab.PaneIDs()[0]
	if b, err = s.SplitPane(a, Down, 0.3); err != nil {
		t.Fatal(err)
	}
	for c, pane := range map[ClientID]ID{"one": a, "two": b} {
		if err := s.Attach(c, 80, 24); err != nil {
			t.Fatal(err)
		}
		if err := s.FocusPane(c, pane); err != nil {
			t.Fatal(err)
		}
	}
	return s, tab, a, b
}

func mustFocus(t *testing.T, s *Session, tab ID, want map[ClientID]ID) {
	t.Helper()
	for c, pane := range want {
		if got, err := s.FocusedPane(c, tab); got != pane || err != nil {
			t.Errorf("client %s has %q focused, want %q (%v)", c, got, pane, err)
		}
	}
}

func cover1(t *testing.T, s *Session, pane ID) ID {
	t.Helper()
	id, err := s.CoverTab(pane)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCoverGivesBackFocusOfEveryClient(t *testing.T) {
	s, tab, a, b := covered(t)
	top := cover1(t, s, b)
	mustFocus(t, s, tab.ID, map[ClientID]ID{"one": top, "two": top})
	if tab.Zoomed != top {
		t.Errorf("zoomed %q", tab.Zoomed)
	}
	if err := s.ClosePane(top); err != nil {
		t.Fatal(err)
	}
	mustFocus(t, s, tab.ID, map[ClientID]ID{"one": a, "two": b})
	if tab.Zoomed != "" || len(tab.PaneIDs()) != 2 || tab.Root.Ratio != 0.7 {
		t.Errorf("tab %+v, root %+v", tab, tab.Root)
	}
}

func TestCoversCloseInAnyOrder(t *testing.T) {
	for _, lowerFirst := range []bool{true, false} {
		s, tab, a, _ := covered(t)
		if err := s.ToggleZoom(a); err != nil {
			t.Fatal(err)
		}
		if err := s.FocusPane("two", a); err != nil {
			t.Fatal(err)
		}
		lower := cover1(t, s, a)
		upper := cover1(t, s, lower)
		order := []ID{upper, lower}
		if lowerFirst {
			order = []ID{lower, upper}
		}
		for _, id := range order {
			if err := s.ClosePane(id); err != nil {
				t.Fatal(err)
			}
		}
		mustFocus(t, s, tab.ID, map[ClientID]ID{"one": a, "two": a})
		if tab.Zoomed != a {
			t.Errorf("lower first %v: zoomed %q, want %q", lowerFirst, tab.Zoomed, a)
		}
	}
}

// Who has gone elsewhere in the tab stays there.
func TestCoverThatIsNotInFrontChangesNothing(t *testing.T) {
	s, tab, a, b := covered(t)
	top := cover1(t, s, a)
	for _, c := range []ClientID{"one", "two"} {
		if err := s.FocusPane(c, b); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ClosePane(top); err != nil {
		t.Fatal(err)
	}
	mustFocus(t, s, tab.ID, map[ClientID]ID{"one": b, "two": b})
	if tab.Zoomed != b {
		t.Errorf("zoomed %q, want %q", tab.Zoomed, b)
	}
}
