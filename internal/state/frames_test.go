package state

import (
	"slices"
	"testing"
)

// The cases follow apply_pane_chrome and zoomed_pane_borders of herdr.
func TestFrames(t *testing.T) {
	s := New()
	s.NewSpace("a", "")
	tab := s.Spaces[0].Tabs[0]
	a := tab.PaneIDs()[0]
	leaf := tab.Root // split as an older server does it
	tab.Root = &Node{Axis: Row, Ratio: 0.5, First: leaf, Second: &Node{Pane: &Pane{ID: "pn_9"}}}
	tab.Cols, tab.Rows = 20, 10
	rooms := func(f Framing) (out []Rect) {
		for _, p := range tab.Frames(f) {
			out = append(out, p.Inner)
		}
		return out
	}
	for name, c := range map[string]struct {
		framing Framing
		want    []Rect
	}{
		"default":             {Framing{}, []Rect{{1, 1, 8, 8}, {11, 1, 8, 8}}},
		"shared line":         {Framing{NoGaps: true}, []Rect{{1, 1, 9, 8}, {11, 1, 8, 8}}},
		"no outer":            {Framing{NoOuter: true}, []Rect{{0, 0, 9, 10}, {11, 0, 9, 10}}},
		"no outer, no gaps":   {Framing{NoOuter: true, NoGaps: true}, []Rect{{0, 0, 10, 10}, {11, 0, 9, 10}}},
		"off, a column apart": {Framing{Borders: FrameOff}, []Rect{{0, 0, 9, 10}, {10, 0, 10, 10}}},
		"off, no gaps":        {Framing{Borders: FrameOff, NoGaps: true}, []Rect{{0, 0, 10, 10}, {10, 0, 10, 10}}},
	} {
		if got := rooms(c.framing); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}

	tab.Zoomed = a
	for framing, want := range map[Framing]Rect{
		{}: {1, 1, 18, 8}, {NoOuter: true}: {0, 0, 20, 10}, {Borders: FrameOff}: {0, 0, 20, 10},
	} {
		if got := rooms(framing); !slices.Equal(got, []Rect{want}) {
			t.Errorf("zoomed %+v: %v", framing, got)
		}
	}

	tab.Root, tab.Zoomed = leaf, ""
	for framing, want := range map[Framing]Rect{
		{}: {0, 0, 20, 10}, {Borders: FrameAlways}: {1, 1, 18, 8}, {Borders: FrameAlways, NoOuter: true}: {0, 0, 20, 10},
	} {
		if got := rooms(framing); !slices.Equal(got, []Rect{want}) {
			t.Errorf("alone %+v: %v", framing, got)
		}
	}
}
