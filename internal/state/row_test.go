package state

import (
	"encoding/json"
	"slices"
	"testing"
)

// sizes are the widths or heights of the panes of a tab, in tree order.
func sizes(t *Tab, axis Axis) []int {
	var out []int
	for _, tile := range t.Layout() {
		_, length := along(tile.Rect, axis)
		out = append(out, length)
	}
	return out
}

func wantSizes(t *testing.T, tab *Tab, axis Axis, want ...int) {
	t.Helper()
	if got := sizes(tab, axis); !slices.Equal(got, want) {
		t.Errorf("sizes %v, want %v", got, want)
	}
}

// rowTab is a tab of 120x120 cells with n panes, each split off the last one
// towards d.
func rowTab(t *testing.T, d Direction, n int) (*Session, *Tab, []ID) {
	t.Helper()
	s := New()
	sp, err := s.FindSpace(s.NewSpace("", ""))
	mustOK(t, err)
	tab := sp.Tabs[0]
	resizeSpace(s, 120, 120)
	ids := tab.PaneIDs()
	for len(ids) < n {
		id, err := s.SplitPane(ids[len(ids)-1], d, 0)
		mustOK(t, err)
		ids = append(ids, id)
	}
	valid(t, s)
	return s, tab, tab.PaneIDs()
}

func TestRowsStayEven(t *testing.T) {
	for _, d := range []Direction{Left, Right, Up, Down} {
		for _, n := range []int{2, 3, 4, 12} {
			s, tab, ids := rowTab(t, d, n)
			wantSizes(t, tab, d.axis(), slices.Repeat([]int{120 / n}, n)...)
			mustOK(t, s.ClosePane(ids[n/2]))
			got := sizes(tab, d.axis())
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
			wantSizes(t, loaded.Session.Spaces[0].Tabs[0], d.axis(), got...)
		}
	}
}

func TestMixedRowCountsAsOneArea(t *testing.T) {
	s, tab, ids := rowTab(t, Right, 2)
	below, err := s.SplitPane(ids[1], Down, 0)
	mustOK(t, err)
	_, err = s.SplitPane(below, Right, 0)
	mustOK(t, err)
	_, err = s.SplitPane(ids[0], Left, 0)
	mustOK(t, err)
	wantSizes(t, tab, Row, 40, 40, 40, 20, 20)
}

func TestDraggedRow(t *testing.T) {
	s, tab, ids := rowTab(t, Right, 4)
	mustOK(t, s.SetBorder(ids[1], Right, 0.5))
	got := sizes(tab, Row)
	if got[0] != 30 || got[3] != 30 || got[1]+got[2] != 60 || got[1] == 30 {
		t.Fatalf("drag changed more than the neighbors: %v", got)
	}
	mustOK(t, s.SetBorder(ids[0], Right, 40.0/60)) // the split of the first two
	left, middle := sizes(tab, Row)[0], sizes(tab, Row)[1]
	added, err := s.SplitPane(ids[3], Right, 0)
	mustOK(t, err)
	wantSizes(t, tab, Row, left, middle, 60-got[1], 15, 15)
	mustOK(t, s.ClosePane(added))
	wantSizes(t, tab, Row, left, middle, 60-got[1], 30)
	mustOK(t, s.ClosePane(ids[0])) // at the edge
	wantSizes(t, tab, Row, left+middle, 60-got[1], 30)
	mustOK(t, s.ClosePane(ids[2])) // in the middle: one neighbor takes it
	got = sizes(tab, Row)
	if got[0] != left+middle && got[1] != 30 || got[0]+got[1] != 120 {
		t.Errorf("both neighbors changed: %v", got)
	}
	mustOK(t, s.EvenRow(ids[1], Right))
	wantSizes(t, tab, Row, 60, 60)
	_, err = s.SplitPane(ids[1], Right, 0)
	mustOK(t, err)
	wantSizes(t, tab, Row, 40, 40, 40)
	valid(t, s)
}

func TestExplicitRatioCountsAsDragged(t *testing.T) {
	s, tab, ids := rowTab(t, Right, 2)
	_, err := s.SplitPane(ids[1], Right, 0.5)
	mustOK(t, err)
	wantSizes(t, tab, Row, 60, 30, 30)
}

func TestSavedUnevenRowStays(t *testing.T) {
	s, tab, _ := rowTab(t, Right, 3)
	resizeSpace(s, 7, 120)
	// As two halvings saved it, without a mark.
	tab.Root.Ratio, tab.Root.Second.Ratio = 0.5, 0.5
	saved := Capture(s, nil)
	mustOK(t, saved.Check())
	wantSizes(t, tab, Row, 4, 2, 1)
	if !tab.Root.Dragged {
		t.Error("an uneven row is not dragged")
	}
}
