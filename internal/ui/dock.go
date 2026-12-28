package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// dockLeast is the least width of the second sidebar, with the line at its left.
	dockLeast = 30
	// dockBeside is the least width the groups keep beside it.
	dockBeside = 40
	// dockShare is its width in percent of the room for both, until the user drags it.
	dockShare = 34
)

// Dock is what a client knows of its second sidebar: which of the overview, files and git are open, and where. It is one
// for all spaces and machines, for what a view shows follows from the active tab.
type Dock struct {
	// Columns are the groups of views, those of a column one above the other.
	Columns [][]DockGroup `json:"columns,omitempty"`
	Width   int           `json:"width,omitempty"` // as dragged, 0 for the default
	// Large are the views that were closed in full width, by the key of the space. They open so again there.
	Large map[state.ID][]state.Kind `json:"large,omitempty"`
}

// DockGroup is views at the same place, of which Front shows.
type DockGroup struct {
	Views []state.Kind `json:"views,omitempty"`
	Front state.Kind   `json:"front,omitempty"`
}

// clean drops from a saved sidebar what this version cannot show: unknown kinds, a view a second time, groups and
// columns without views, a front that is none of its views and a negative width.
func (d *Dock) clean() {
	seen := map[state.Kind]bool{}
	for i := range d.Columns {
		for j := range d.Columns[i] {
			g := &d.Columns[i][j]
			g.Views = slices.DeleteFunc(g.Views, func(k state.Kind) bool {
				drop := seen[k] || k != state.KindOverview && k != state.KindFiles && k != state.KindGit
				seen[k] = true
				return drop
			})
			if len(g.Views) > 0 && !slices.Contains(g.Views, g.Front) {
				g.Front = g.Views[0]
			}
		}
	}
	d.prune()
	d.Width = max(d.Width, 0)
}

// prune removes the groups and columns without views.
func (d *Dock) prune() {
	for i := range d.Columns {
		d.Columns[i] = slices.DeleteFunc(d.Columns[i], func(g DockGroup) bool { return len(g.Views) == 0 })
	}
	d.Columns = slices.DeleteFunc(d.Columns, func(column []DockGroup) bool { return len(column) == 0 })
}

// group is the one that holds a view, nil without one.
func (d *Dock) group(kind state.Kind) *DockGroup {
	for _, column := range d.Columns {
		for i := range column {
			if slices.Contains(column[i].Views, kind) {
				return &column[i]
			}
		}
	}
	return nil
}

func (d *Dock) holds(kind state.Kind) bool { return d.group(kind) != nil }

// front reports that the view shows, if the sidebar does.
func (d *Dock) front(kind state.Kind) bool {
	g := d.group(kind)
	return g != nil && g.Front == kind
}

// open puts a view in front, a new one behind the last tab of the first group.
func (d *Dock) open(kind state.Kind) {
	if g := d.group(kind); g != nil {
		g.Front = kind
		return
	}
	if len(d.Columns) == 0 {
		d.Columns = [][]DockGroup{{{}}}
	}
	g := &d.Columns[0][0]
	g.Views, g.Front = append(g.Views, kind), kind
}

// close takes a view out and returns the one that shows in its place, "" for none. A group without views goes.
func (d *Dock) close(kind state.Kind) (next state.Kind) {
	g := d.group(kind)
	if g == nil {
		return ""
	}
	i := slices.Index(g.Views, kind)
	g.Views = slices.Delete(g.Views, i, i+1)
	if g.Front == kind && len(g.Views) > 0 {
		g.Front = g.Views[min(i, len(g.Views)-1)]
	}
	if len(g.Views) > 0 {
		return g.Front
	}
	d.prune()
	return ""
}

// width is that of the sidebar beside the groups if both have room columns, 0 without views and where there is no room
// for both.
func (d *Dock) width(room int) int {
	if len(d.Columns) == 0 || room < dockLeast+dockBeside {
		return 0
	}
	w := d.Width
	if w == 0 {
		w = room * dockShare / 100
	}
	return min(max(w, dockLeast), room-dockBeside)
}

// setLarge remembers in which size a view was closed in a space.
func (d *Dock) setLarge(space state.ID, kind state.Kind, large bool) {
	kinds := slices.DeleteFunc(slices.Clone(d.Large[space]), func(k state.Kind) bool { return k == kind })
	if large {
		kinds = append(kinds, kind)
	}
	switch {
	case len(kinds) == 0:
		delete(d.Large, space)
	case d.Large == nil:
		d.Large = map[state.ID][]state.Kind{space: kinds}
	default:
		d.Large[space] = kinds
	}
}
