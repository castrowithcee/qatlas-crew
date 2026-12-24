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
	if id, ok, err := s.Neighbor(left, Right); err != nil || !ok || id != right {
		t.Errorf("neighbor = %q %v %v, want %q", id, ok, err, right)
	}
}

func TestSetZoom(t *testing.T) {
	s, tab, left, right := twoPanes(t)
	steps := []struct {
		pane ID
		on   bool
		want ID
		emit bool
	}{
		{left, true, left, true},
		{left, true, left, false},
		{right, true, right, true},
		{left, false, "", true}, // off ends the zoom of the tab
		{left, false, "", false},
	}
	for i, step := range steps {
		before := s.EventSeq
		if err := s.SetZoom(step.pane, step.on); err != nil {
			t.Fatal(err)
		}
		if tab.Zoomed != step.want || (s.EventSeq != before) != step.emit {
			t.Errorf("step %d: zoomed %q, events %d", i, tab.Zoomed, s.EventSeq-before)
		}
	}
}
