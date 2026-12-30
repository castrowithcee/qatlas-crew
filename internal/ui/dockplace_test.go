package ui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// dockOf reads an arrangement: columns parted by "|", their groups by "/", the views in front with a "*".
func dockOf(text string) *Dock {
	d := &Dock{}
	for column := range strings.SplitSeq(text, "|") {
		var groups []DockGroup
		for tabs := range strings.SplitSeq(column, "/") {
			var g DockGroup
			for name := range strings.FieldsSeq(tabs) {
				kind := state.Kind(strings.TrimSuffix(name, "*"))
				if g.Views = append(g.Views, kind); g.Front == "" || strings.HasSuffix(name, "*") {
					g.Front = kind
				}
			}
			groups = append(groups, g)
		}
		d.Columns = append(d.Columns, groups)
	}
	return d
}

// arrangement is what dockOf reads.
func (d *Dock) arrangement() string {
	var columns []string
	for _, column := range d.Columns {
		var groups []string
		for _, g := range column {
			var names []string
			for _, kind := range g.Views {
				name := string(kind)
				if kind == g.Front && len(g.Views) > 1 {
					name += "*"
				}
				names = append(names, name)
			}
			groups = append(groups, strings.Join(names, " "))
		}
		columns = append(columns, strings.Join(groups, "/"))
	}
	return strings.Join(columns, "|")
}

var viewSides = []dropSide{dropRight, dropLeft, dropUp, dropDown}

func TestShiftAView(t *testing.T) {
	for _, c := range []struct {
		from string
		kind state.Kind
		want [4]string // to the right, to the left, up and down, "" for no way
	}{
		{"files", "files", [4]string{}},
		{"files git*", "git", [4]string{"files|git", "git|files", "git/files", "files/git"}},
		{"files git*", "files", [4]string{"git|files", "files|git", "files/git", "git/files"}},
		{"files|git", "files", [4]string{"git|files", "", "", ""}},
		{"files/git", "git", [4]string{"files|git", "git|files", "git/files", ""}},
		{"files/git", "files", [4]string{"git|files", "files|git", "", "git/files"}},
		{"files/git|overview", "files", [4]string{"git|overview|files", "files|git|overview", "", "git/files|overview"}},
		{"overview files|git", "git", [4]string{"", "git|overview* files", "", ""}},
		{"git", "files", [4]string{}},
	} {
		for i, side := range viewSides {
			d := dockOf(c.from)
			ok, want := d.shift(c.kind, side), c.want[i]
			if want == "" {
				want = dockOf(c.from).arrangement()
			}
			if got := d.arrangement(); got != want || ok != (c.want[i] != "") {
				t.Errorf("%s: %s to %d is %q, %t, want %q", c.from, c.kind, side, got, ok, want)
			}
			if ok && !d.front(c.kind) {
				t.Errorf("%s: %s to %d is not in front", c.from, c.kind, side)
			}
		}
	}
}

func TestPlaceAView(t *testing.T) {
	for _, c := range []struct {
		from     string
		kind, at state.Kind
		want     [5]string // in the group of at, then as TestShiftAView
	}{
		{"files|git", "git", "files", [5]string{"files git*", "files|git", "git|files", "git/files", "files/git"}},
		{"files git*|overview", "git", "git", [5]string{"", "files|git|overview", "git|files|overview",
			"git/files|overview", "files/git|overview"}},
		{"files", "files", "files", [5]string{}},
		{"files", "files", "git", [5]string{}},
	} {
		for i, side := range append([]dropSide{dropIn}, viewSides...) {
			d := dockOf(c.from)
			ok, want := d.place(c.kind, c.at, side), c.want[i]
			if want == "" {
				want = dockOf(c.from).arrangement()
			}
			if got := d.arrangement(); got != want || ok != (c.want[i] != "") {
				t.Errorf("%s: %s at %s, %d is %q, %t, want %q", c.from, c.kind, c.at, side, got, ok, want)
			}
		}
	}
}

// TestEveryArrangementIsInTheMenu finds each one that place leads to with the entries of the menu alone.
func TestEveryArrangementIsInTheMenu(t *testing.T) {
	kinds := []state.Kind{state.KindOverview, state.KindFiles, state.KindGit}
	from := func(step func(d *Dock, found func(Dock))) map[string]bool {
		seen, next := map[string]bool{}, []Dock{*dockOf("overview files git")}
		for len(next) > 0 {
			d := next[0]
			next = next[1:]
			// Which view is in front says nothing about where they are, and neither does the order of tabs.
			for _, column := range d.Columns {
				for i := range column {
					slices.Sort(column[i].Views)
					column[i].Front = column[i].Views[0]
				}
			}
			if key := d.arrangement(); !seen[key] {
				seen[key] = true
				step(&d, func(d Dock) { next = append(next, d) })
			}
		}
		return seen
	}
	placed := from(func(d *Dock, found func(Dock)) {
		for _, kind := range kinds {
			for _, at := range kinds {
				for _, side := range allSides {
					if c := d.clone(); c.place(kind, at, side) {
						found(c)
					}
				}
			}
		}
	})
	chosen := from(func(d *Dock, found func(Dock)) {
		for _, kind := range kinds {
			for _, side := range viewSides {
				if c := d.clone(); c.shift(kind, side) {
					found(c)
				}
			}
			c := d.clone()
			c.joinTabs(kind)
			found(c)
		}
	})
	for a := range placed {
		if !chosen[a] {
			t.Errorf("no way to %s", a)
		}
	}
}

// Whatever is dragged shows as it was dragged, and in other rooms in proportion.
func TestSharesKeepSizes(t *testing.T) {
	for _, sizes := range [][]int{{24, 70}, {25, 31, 44}, {5, 5, 9}, {40}} {
		room := 0
		for _, n := range sizes {
			room += n
		}
		if got := spread(sharesOf(sizes), room, 5); !slices.Equal(got, sizes) {
			t.Errorf("%v became %v", sizes, got)
		}
	}
	for _, c := range []struct {
		shares      []float64
		room, least int
		want        []int
	}{
		{[]float64{0, 0, 0}, 20, 5, []int{7, 6, 7}},
		{[]float64{0.5, 1.5}, 40, 5, []int{10, 30}},
		{[]float64{0.1, 1.9}, 40, 5, []int{5, 35}},
		{[]float64{0.1, 0.1, 2.8}, 16, 5, []int{5, 5, 6}},
		{[]float64{1, 1}, 6, 5, []int{3, 3}}, // too little for both
	} {
		if got := spread(c.shares, c.room, c.least); !slices.Equal(got, c.want) {
			t.Errorf("%v of %d: %v, want %v", c.shares, c.room, got, c.want)
		}
	}
}

func TestSizeOfTheSecondSidebar(t *testing.T) {
	for _, c := range []struct {
		views         string
		side          DockSide
		width, height int // as dragged
		main          Rect
		want          int
	}{
		{"files", DockRight, 0, 0, Rect{Width: 134, Height: 24}, 45},
		{"files", DockLeft, 0, 0, Rect{Width: 134, Height: 24}, 45},
		{"files", DockRight, 500, 0, Rect{Width: 134, Height: 24}, 94},
		{"files", DockLeft, 5, 0, Rect{Width: 134, Height: 24}, dockLeast},
		{"files", DockRight, 0, 0, Rect{Width: 69, Height: 24}, 0},
		{"files|git", DockRight, 0, 0, Rect{Width: 134, Height: 24}, 58},
		{"files|git", DockRight, 35, 0, Rect{Width: 134, Height: 24}, 50},
		{"files|git", DockRight, 0, 0, Rect{Width: 80, Height: 24}, 30}, // as tabs
		{"files", DockTop, 90, 0, Rect{Width: 134, Height: 27}, 10},
		{"files", DockBottom, 90, 0, Rect{Width: 134, Height: 26}, 10},
		{"files", DockBottom, 0, 100, Rect{Width: 134, Height: 26}, 17},
		{"files/git/overview", DockBottom, 0, 7, Rect{Width: 134, Height: 26}, 15},
		{"files/git/overview", DockBottom, 0, 7, Rect{Width: 134, Height: 22}, 7}, // as tabs
		{"files", DockTop, 0, 0, Rect{Width: 134, Height: 14}, 0},
		{"files", DockTop, 0, 0, Rect{Width: 134, Height: 15}, dockLow},
	} {
		d := dockOf(c.views)
		d.Side, d.Width, d.Height = c.side, c.width, c.height
		if got := d.size(c.main); got != c.want {
			t.Errorf("%s at %q in %dx%d, dragged %d and %d: %d, want %d", c.views, c.side, c.main.Width, c.main.Height,
				c.width, c.height, got, c.want)
		}
	}
	if got := (&Dock{}).size(Rect{Width: 500, Height: 500}); got != 0 {
		t.Errorf("without views it has %d", got)
	}
}

func TestCloneSharesNothing(t *testing.T) {
	d := dockOf("overview files|git")
	d.Widths = []float64{0.5, 1.5}
	c := d.clone()
	c.Widths[0] = 1
	c.Columns[0][0].Views[0] = "other"
	c.place(state.KindGit, state.KindFiles, dropIn)
	want := dockOf("overview files|git")
	want.Widths = []float64{0.5, 1.5}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("%+v", d)
	}
}
