package state

import "testing"

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func valid(t *testing.T, s *Session) {
	t.Helper()
	if err := s.Validate(); err != nil {
		t.Fatalf("invalid state: %v", err)
	}
}

// newTab returns a session with one space, its first tab and first pane.
func newTab(t *testing.T) (*Session, *Tab, ID) {
	t.Helper()
	s := New()
	sp, err := s.FindSpace(s.NewSpace("a", ""))
	mustOK(t, err)
	tab := sp.Tabs[0]
	return s, tab, tab.PaneIDs()[0]
}

// resizeSpace is what a client of that size does by acting in the first space.
func resizeSpace(s *Session, cols, rows int) {
	sp := s.Spaces[0]
	sp.Cols, sp.Rows = cols, rows
	s.fit(sp, "")
}

func TestSplitPlacesNewPane(t *testing.T) {
	s, tab, p1 := newTab(t)
	p2, err := s.SplitPane(p1, Right, 0)
	mustOK(t, err)
	p3, err := s.SplitPane(p1, Down, 0.25)
	mustOK(t, err)
	p4, err := s.SplitPane(p1, Left, 0)
	mustOK(t, err)
	valid(t, s)
	if got := neighbor1(t, s, p1, Right); got != p3 && got != p2 {
		t.Errorf("right of p1 = %s", got)
	}
	if got := neighbor1(t, s, p4, Right); got != p1 && got != p3 {
		t.Errorf("right of p4 = %s", got)
	}
	if len(tab.PaneIDs()) != 4 {
		t.Errorf("panes = %v", tab.PaneIDs())
	}
	if _, err := s.SplitPane(p1, 0, 0); err == nil {
		t.Error("invalid direction accepted")
	}
}

func neighbor1(t *testing.T, s *Session, p ID, d Direction) ID {
	t.Helper()
	id, ok, err := s.Neighbor(p, d)
	mustOK(t, err)
	if !ok {
		t.Fatalf("no neighbour of %s towards %d", p, d)
	}
	return id
}

func TestNeighborInGrid(t *testing.T) {
	s, _, tl := newTab(t)
	resizeSpace(s, 80, 24)
	tr, _ := s.SplitPane(tl, Right, 0)
	bl, _ := s.SplitPane(tl, Down, 0)
	br, _ := s.SplitPane(tr, Down, 0)
	for _, c := range []struct {
		from ID
		d    Direction
		want ID
	}{
		{tl, Right, tr}, {tl, Down, bl}, {br, Left, bl}, {br, Up, tr}, {bl, Right, br}, {tr, Left, tl},
	} {
		if got := neighbor1(t, s, c.from, c.d); got != c.want {
			t.Errorf("%s dir %d = %s, want %s", c.from, c.d, got, c.want)
		}
	}
	if _, ok, _ := s.Neighbor(tl, Left); ok {
		t.Error("neighbour beyond the edge")
	}
}

func TestCloseGivesRoomToSibling(t *testing.T) {
	s, tab, p1 := newTab(t)
	p2, _ := s.SplitPane(p1, Right, 0)
	p3, _ := s.SplitPane(p2, Down, 0)
	mustOK(t, s.ClosePane(p2))
	valid(t, s)
	if got := tab.PaneIDs(); len(got) != 2 || got[0] != p1 || got[1] != p3 {
		t.Errorf("panes = %v", got)
	}
	mustOK(t, s.ClosePane(p3))
	mustOK(t, s.ClosePane(p1)) // last pane closes tab and space
	if len(s.Spaces) != 0 {
		t.Error("space survived its last pane")
	}
}

func TestRatioSwapZoom(t *testing.T) {
	s, tab, p1 := newTab(t)
	p2, _ := s.SplitPane(p1, Right, 0)
	mustOK(t, s.SetRatio(p2, 0.75))
	l := tab.Layout()
	if l[0].Rect.W != 20 || l[1].Rect.W != 60 {
		t.Errorf("layout %+v", l)
	}
	mustOK(t, s.SetRatio(p1, 5)) // clamped
	valid(t, s)
	mustOK(t, s.SwapPanes(p1, p2))
	if ids := tab.PaneIDs(); ids[0] != p2 || ids[1] != p1 {
		t.Errorf("after swap %v", ids)
	}
	mustOK(t, s.ToggleZoom(p1))
	if l := tab.Layout(); len(l) != 1 || l[0].Pane != p1 || l[0].Rect != (Rect{0, 0, 80, 24}) {
		t.Errorf("zoom layout %+v", l)
	}
	valid(t, s)
	mustOK(t, s.ToggleZoom(p1))
	if tab.Zoomed != "" {
		t.Error("zoom not ended")
	}
	if s.SetRatio(p1, 0.5) == nil && len(tab.PaneIDs()) == 1 {
		t.Error("ratio on unsplit pane")
	}
}

func TestTinyTabStillTiles(t *testing.T) {
	s, _, p := newTab(t)
	resizeSpace(s, 3, 2)
	for range 6 {
		p, _ = s.SplitPane(p, Right, 0)
	}
	valid(t, s)
}

// Every border must name a pane and side with which SetBorder moves it.
func TestBordersMoveTheirOwnSplit(t *testing.T) {
	s, tab, a := newTab(t)
	b, _ := s.SplitPane(a, Right, 0)
	_, _ = s.SplitPane(a, Down, 0)
	c, _ := s.SplitPane(a, Right, 0)
	_, _ = s.SplitPane(b, Down, 0)
	_, _ = s.SplitPane(c, Down, 0)
	n := len(tab.Borders())
	if n != len(tab.PaneIDs())-1 {
		t.Fatalf("%d borders for %d panes", n, len(tab.PaneIDs()))
	}
	for i := range n {
		at := tab.Borders()[i]
		mustOK(t, s.SetBorder(at.Pane, at.Side, 0.25))
		moved := tab.Borders()[i]
		start, room := at.Area.X, at.Area.W
		if at.Side == Down {
			start, room = at.Area.Y, at.Area.H
		}
		if want := start + (room+2)/4; moved.Pos != want {
			t.Errorf("border %d of %s sits at %d, want %d", i, at.Pane, moved.Pos, want)
		}
	}
	mustOK(t, s.ToggleZoom(a))
	if len(tab.Borders()) != 0 {
		t.Error("borders in a zoomed tab")
	}
}
