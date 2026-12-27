package state

import (
	"errors"
	"strings"
	"testing"
)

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
	if got := panesOf(s.Spaces[0]); len(got) != 4 || len(tab.PaneIDs()) != 1 {
		t.Errorf("panes = %v", got)
	}
	if _, err := s.SplitPane(p1, 0, 0); err == nil {
		t.Error("invalid direction accepted")
	}
}

func neighbor1(t *testing.T, s *Session, p ID, d Direction) ID {
	t.Helper()
	id, ok, err := s.Neighbor("", p, d)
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
	if _, ok, _ := s.Neighbor("", tl, Left); ok {
		t.Error("neighbour beyond the edge")
	}
}

func TestCloseGivesRoomToSibling(t *testing.T) {
	s, _, p1 := newTab(t)
	p2, _ := s.SplitPane(p1, Right, 0)
	p3, _ := s.SplitPane(p2, Down, 0)
	mustOK(t, s.ClosePane(p2))
	valid(t, s)
	if got := panesOf(s.Spaces[0]); len(got) != 2 || got[0] != p1 || got[1] != p3 {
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
	sp := s.Spaces[0]
	p2, _ := s.SplitPane(p1, Right, 0)
	_, other, _ := s.FindPane(p2)
	mustOK(t, s.SetStackRatio(other.Stack, 0.75))
	wantSizes(t, sp, Row, 20, 60)
	mustOK(t, s.SetStackRatio(tab.Stack, 5)) // clamped
	valid(t, s)
	mustOK(t, s.SwapPanes(p1, p2))
	if ids := panesOf(sp); ids[0] != p2 || ids[1] != p1 {
		t.Errorf("after swap %v", ids)
	}
	mustOK(t, s.ToggleZoom("", p1))
	if !sp.Zoomed || tab.Cols != 80 || tab.Rows != 24 {
		t.Errorf("zoomed %v, tab %+v", sp.Zoomed, tab)
	}
	valid(t, s)
	mustOK(t, s.ToggleZoom("", p1))
	if sp.Zoomed {
		t.Error("zoom not ended")
	}
	mustOK(t, s.ClosePane(p2))
	if !errors.Is(s.SetStackRatio(tab.Stack, 0.5), ErrInvalid) {
		t.Error("ratio of the only stack")
	}
	behind, err := s.NewTabIn(tab.Stack, "", "")
	mustOK(t, err)
	_, next, _ := s.FindTab(behind)
	if err := s.SwapPanes(p1, next.PaneIDs()[0]); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "qcrew tab move") {
		t.Errorf("swap within a stack: %v", err)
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

// Every border must name a stack and side with which SetStackBorder moves it.
func TestBordersMoveTheirOwnSplit(t *testing.T) {
	s, _, a := newTab(t)
	sp := s.Spaces[0]
	b, _ := s.SplitPane(a, Right, 0)
	_, _ = s.SplitPane(a, Down, 0)
	c, _ := s.SplitPane(a, Right, 0)
	_, _ = s.SplitPane(b, Down, 0)
	_, _ = s.SplitPane(c, Down, 0)
	n := len(sp.Borders())
	if n != len(sp.Tabs)-1 {
		t.Fatalf("%d borders for %d tabs", n, len(sp.Tabs))
	}
	for i := range n {
		at := sp.Borders()[i]
		mustOK(t, s.SetStackBorder(at.Stack, at.Side, 0.25))
		moved := sp.Borders()[i]
		start, room := at.Area.X, at.Area.W
		if at.Side == Down {
			start, room = at.Area.Y, at.Area.H
		}
		if want := start + (room+2)/4; moved.Pos != want {
			t.Errorf("border %d of %s sits at %d, want %d", i, at.Stack, moved.Pos, want)
		}
	}
	mustOK(t, s.ToggleZoom("", a))
	if len(sp.Borders()) != 0 {
		t.Error("borders in a zoomed space")
	}
}
