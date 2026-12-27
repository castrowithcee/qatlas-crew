package state

import (
	"encoding/json"
	"slices"
	"testing"
)

// sizes are the widths or heights of the stacks of a space, in tree order.
func sizes(sp *Space, axis Axis) []int {
	var out []int
	for _, st := range sp.Stacks() {
		_, length := along(st.Rect, axis)
		out = append(out, length)
	}
	return out
}

func wantSizes(t *testing.T, sp *Space, axis Axis, want ...int) {
	t.Helper()
	if got := sizes(sp, axis); !slices.Equal(got, want) {
		t.Errorf("sizes %v, want %v", got, want)
	}
}

// panesOf lists the panes of a space, in the order of its stacks.
func panesOf(sp *Space) (ids []ID) {
	for _, st := range sp.Stacks() {
		for _, t := range sp.StackTabs(st.ID) {
			ids = append(ids, t.PaneIDs()...)
		}
	}
	return ids
}

// rowOfPanes is a space of 120x120 cells with n panes, each split off the last one
// towards d.
func rowOfPanes(t *testing.T, d Direction, n int) (*Session, *Space, []ID) {
	t.Helper()
	s := New()
	sp, err := s.FindSpace(s.NewSpace("", ""))
	mustOK(t, err)
	resizeSpace(s, 120, 120)
	ids := panesOf(sp)
	for len(ids) < n {
		id, err := s.SplitPane(ids[len(ids)-1], d, 0)
		mustOK(t, err)
		ids = append(ids, id)
	}
	valid(t, s)
	return s, sp, panesOf(sp)
}

func TestRowsStayEven(t *testing.T) {
	for _, d := range []Direction{Left, Right, Up, Down} {
		for _, n := range []int{2, 3, 4, 12} {
			s, sp, ids := rowOfPanes(t, d, n)
			wantSizes(t, sp, d.axis(), slices.Repeat([]int{120 / n}, n)...)
			mustOK(t, s.ClosePane(ids[n/2]))
			got := sizes(sp, d.axis())
			if slices.Max(got)-slices.Min(got) > 1 {
				t.Errorf("direction %d, %d panes, one closed: %v", d, n, got)
			}
			roundTrip(t, s)
			saved := Capture(s, nil)
			data, err := json.Marshal(saved)
			mustOK(t, err)
			var loaded Saved
			mustOK(t, json.Unmarshal(data, &loaded))
			mustOK(t, loaded.Check())
			wantSizes(t, loaded.Session.Spaces[0], d.axis(), got...)
		}
	}
}

func TestMixedRowCountsAsOneArea(t *testing.T) {
	s, sp, ids := rowOfPanes(t, Right, 2)
	below, err := s.SplitPane(ids[1], Down, 0)
	mustOK(t, err)
	_, err = s.SplitPane(below, Right, 0)
	mustOK(t, err)
	_, err = s.SplitPane(ids[0], Left, 0)
	mustOK(t, err)
	wantSizes(t, sp, Row, 40, 40, 40, 20, 20)
}

func TestDraggedRow(t *testing.T) {
	s, sp, ids := rowOfPanes(t, Right, 4)
	mustOK(t, s.SetBorder(ids[1], Right, 0.5))
	got := sizes(sp, Row)
	if got[0] != 30 || got[3] != 30 || got[1]+got[2] != 60 || got[1] == 30 {
		t.Fatalf("drag changed more than the neighbors: %v", got)
	}
	mustOK(t, s.SetBorder(ids[0], Right, 40.0/60)) // the split of the first two
	left, middle := sizes(sp, Row)[0], sizes(sp, Row)[1]
	added, err := s.SplitPane(ids[3], Right, 0)
	mustOK(t, err)
	wantSizes(t, sp, Row, left, middle, 60-got[1], 15, 15)
	mustOK(t, s.ClosePane(added))
	wantSizes(t, sp, Row, left, middle, 60-got[1], 30)
	mustOK(t, s.ClosePane(ids[0])) // at the edge
	wantSizes(t, sp, Row, left+middle, 60-got[1], 30)
	mustOK(t, s.ClosePane(ids[2])) // in the middle: one neighbor takes it
	got = sizes(sp, Row)
	if got[0] != left+middle && got[1] != 30 || got[0]+got[1] != 120 {
		t.Errorf("both neighbors changed: %v", got)
	}
	mustOK(t, s.EvenRow(ids[1], Right))
	wantSizes(t, sp, Row, 60, 60)
	_, err = s.SplitPane(ids[1], Right, 0)
	mustOK(t, err)
	wantSizes(t, sp, Row, 40, 40, 40)
	valid(t, s)
}

func TestExplicitRatioCountsAsDragged(t *testing.T) {
	s, sp, ids := rowOfPanes(t, Right, 2)
	_, err := s.SplitPane(ids[1], Right, 0.5)
	mustOK(t, err)
	wantSizes(t, sp, Row, 60, 30, 30)
}
