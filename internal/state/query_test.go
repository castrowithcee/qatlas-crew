// The test cases in this file are adapted from herdr (src/app/api/panes.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package state

import "testing"

func twoPanes(t *testing.T) (s *Session, tab *Tab, left, right ID) {
	t.Helper()
	s, tab, left = newTab(t)
	right, err := s.SplitPane(left, Right, 0)
	mustOK(t, err)
	return s, tab, left, right
}

func TestEdgesAndNeighbor(t *testing.T) {
	s, _, left, right := twoPanes(t)
	l, r, u, d, err := s.Edges(right)
	if err != nil || l || !r || !u || !d {
		t.Errorf("edges of the right pane: %v %v %v %v, %v", l, r, u, d, err)
	}
	if id, ok, err := s.Neighbor("", left, Right); err != nil || !ok || id != right {
		t.Errorf("neighbor = %q %v %v, want %q", id, ok, err, right)
	}
}

func TestZoomTakesOneClientToThePane(t *testing.T) {
	s, tab, left, right := twoPanes(t)
	sp := s.Spaces[0]
	for _, c := range []ClientID{"c", "d"} {
		mustOK(t, s.Attach(c, 80, 24))
		mustOK(t, s.FocusPane(c, left))
	}
	mustOK(t, s.SetZoom("c", right, true))
	valid(t, s)
	at(t, s, "c", right)
	at(t, s, "d", left)
	if !sp.Zoomed || tab.Cols != 80 {
		t.Errorf("space %+v", sp)
	}
	mustOK(t, s.ToggleZoom("c", left)) // goes on to the other pane
	at(t, s, "c", left)
	if !sp.Zoomed {
		t.Error("the zoom has ended")
	}
	mustOK(t, s.ToggleZoom("c", left))
	if sp.Zoomed {
		t.Error("the zoom goes on")
	}
	seq := s.EventSeq
	mustOK(t, s.SetZoom("c", right, false))
	if s.EventSeq != seq {
		t.Error("ending no zoom reports a change")
	}
	at(t, s, "c", left)
}

func TestNeighborIsTheActiveTabThere(t *testing.T) {
	s, _, left, right := twoPanes(t)
	_, beside, _ := s.FindPane(right)
	behind, err := s.NewTabIn(beside.Stack, "", "")
	mustOK(t, err)
	_, second, _ := s.FindTab(behind)
	next := func(c ClientID, want ID) {
		t.Helper()
		if id, ok, err := s.Neighbor(c, left, Right); err != nil || !ok || id != want {
			t.Errorf("neighbor for %q = %q %v %v, want %q", c, id, ok, err, want)
		}
	}
	next("", right)
	mustOK(t, s.Attach("c", 80, 24))
	mustOK(t, s.SelectTab("c", behind))
	mustOK(t, s.Attach("d", 80, 24))
	mustOK(t, s.SelectTab("d", beside.ID))
	next("c", second.PaneIDs()[0])
	next("d", right)
	next("", right) // d acted last
	mustOK(t, s.Detach("d"))
	mustOK(t, s.Detach("c"))
	next("", right)
}
