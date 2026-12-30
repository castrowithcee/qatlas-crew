package ui

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Dock is what a client knows of its second sidebar: which of the overview, files, git and the prompt are open, and
// where. It is one for all spaces and machines, for what a view shows follows from the active tab.
type Dock struct {
	// Columns are the groups of views, those of a column one above the other.
	Columns [][]DockGroup `json:"columns,omitempty"`
	// Widths are the shares of the columns, nil for equal ones.
	Widths []float64 `json:"widths,omitempty"`
	Side   DockSide  `json:"side,omitempty"`
	Width  int       `json:"width,omitempty"`  // as dragged at the left or right, 0 for the default
	Height int       `json:"height,omitempty"` // as dragged at the top or bottom, 0 for the default
	// Folded says that the sidebar is collapsed: its views stay where they are, but none shows.
	Folded bool `json:"folded,omitempty"`
	// Large are the views that were closed in full width, by the key of the space. They open so again there.
	Large map[state.ID][]state.Kind `json:"large,omitempty"`

	last state.Kind // the view that was opened last
}

// DockSide is where the second sidebar stands beside the groups of tabs.
type DockSide string

// The sides of the groups.
const (
	DockRight  DockSide = ""
	DockLeft   DockSide = "left"
	DockTop    DockSide = "top"
	DockBottom DockSide = "bottom"
)

// dockDirections are the ways from the groups to the second sidebar.
var dockDirections = map[DockSide]state.Direction{
	DockRight: state.Right, DockLeft: state.Left, DockTop: state.Up, DockBottom: state.Down,
}

// DockGroup is views at the same place, of which Front shows.
type DockGroup struct {
	Views []state.Kind `json:"views,omitempty"`
	Front state.Kind   `json:"front,omitempty"`
	Share float64      `json:"share,omitempty"` // of the height of its column, 0 for 1
}

// UnmarshalJSON leaves out what has the wrong type, so that a damaged value costs no more than itself.
func (d *Dock) UnmarshalJSON(data []byte) error {
	type plain Dock
	err := json.Unmarshal(data, (*plain)(d))
	if wrong := (*json.UnmarshalTypeError)(nil); errors.As(err, &wrong) {
		return nil
	}
	return err
}

// clean drops from a saved sidebar what this version cannot show: unknown kinds, a view a second time, groups and
// columns without views, a front that is none of its views, an unknown side and sizes that make no sense.
func (d *Dock) clean() {
	seen := map[state.Kind]bool{}
	for i := range d.Columns {
		for j := range d.Columns[i] {
			g := &d.Columns[i][j]
			g.Views = slices.DeleteFunc(g.Views, func(k state.Kind) bool {
				drop := seen[k] || k != state.KindOverview && k != state.KindFiles && k != state.KindGit && k != kindPrompt
				seen[k] = true
				return drop
			})
			if len(g.Views) > 0 && !slices.Contains(g.Views, g.Front) {
				g.Front = g.Views[0]
			}
			if !isShare(g.Share) {
				g.Share = 0
			}
		}
	}
	d.prune()
	if _, ok := dockDirections[d.Side]; !ok {
		d.Side = DockRight
	}
	if slices.ContainsFunc(d.Widths, func(share float64) bool { return !isShare(share) }) {
		d.Widths = nil
	}
	d.Width, d.Height = max(d.Width, 0), max(d.Height, 0)
}

// isShare reports a share that dragging can make.
func isShare(share float64) bool { return share > 0.001 && share < 1000 }

// prune removes the groups and columns without views. Another number of columns is as wide as each other again.
func (d *Dock) prune() {
	for i := range d.Columns {
		d.Columns[i] = slices.DeleteFunc(d.Columns[i], func(g DockGroup) bool { return len(g.Views) == 0 })
	}
	d.Columns = slices.DeleteFunc(d.Columns, func(column []DockGroup) bool { return len(column) == 0 })
	if len(d.Widths) != len(d.Columns) {
		d.Widths = nil
	}
	d.Folded = d.Folded && len(d.Columns) > 0
}

// at is the column of a view and the place of its group in that, -1 without one.
func (d *Dock) at(kind state.Kind) (column, row int) {
	for i, groups := range d.Columns {
		if j := slices.IndexFunc(groups, func(g DockGroup) bool { return slices.Contains(g.Views, kind) }); j >= 0 {
			return i, j
		}
	}
	return -1, -1
}

// group is the one that holds a view, nil without one.
func (d *Dock) group(kind state.Kind) *DockGroup {
	i, j := d.at(kind)
	if i < 0 {
		return nil
	}
	return &d.Columns[i][j]
}

func (d *Dock) holds(kind state.Kind) bool { return d.group(kind) != nil }

// front reports that the view is in front of its group.
func (d *Dock) front(kind state.Kind) bool {
	g := d.group(kind)
	return g != nil && g.Front == kind
}

// lead is the view that shows where only one has room: the one opened last, else that of the first group. It is "" in an
// empty sidebar.
func (d *Dock) lead() state.Kind {
	switch {
	case d.front(d.last):
		return d.last
	case len(d.Columns) > 0:
		return d.Columns[0][0].Front
	}
	return ""
}

// together is all views as the tabs of one group.
func (d *Dock) together(front state.Kind) DockGroup {
	g := DockGroup{Front: front}
	for _, column := range d.Columns {
		for _, one := range column {
			g.Views = append(g.Views, one.Views...)
		}
	}
	return g
}

// open puts a view in front, which expands the sidebar. A new one goes behind the last tab of the group that holds
// beside, else of the first one.
func (d *Dock) open(kind, beside state.Kind) {
	d.last, d.Folded = kind, false
	if g := d.group(kind); g != nil {
		g.Front = kind
		return
	}
	if len(d.Columns) == 0 {
		d.Columns = [][]DockGroup{{{}}}
	}
	g := d.group(beside)
	if g == nil {
		g = &d.Columns[0][0]
	}
	g.Views, g.Front = append(g.Views, kind), kind
}

// close takes a view out. A group without views gives its room back.
func (d *Dock) close(kind state.Kind) {
	g := d.group(kind)
	if g == nil {
		return
	}
	i := slices.Index(g.Views, kind)
	g.Views = slices.Delete(g.Views, i, i+1)
	if g.Front == kind && len(g.Views) > 0 {
		g.Front = g.Views[min(i, len(g.Views)-1)]
	}
	d.prune()
}

// place puts a view into the group that holds at, or into a group of its own on that side of it. It reports whether
// there was something to do.
func (d *Dock) place(kind, at state.Kind, side dropSide) bool {
	from, to := d.group(kind), d.group(at)
	switch {
	case from == nil || to == nil:
		return false
	case from != to:
	case side == dropIn || len(from.Views) == 1:
		return false
	case at == kind: // which names the group no more once it has left
		at = from.Views[slices.IndexFunc(from.Views, func(k state.Kind) bool { return k != kind })]
	}
	d.close(kind)
	d.last = kind
	if side == dropIn {
		d.open(kind, at)
		return true
	}
	made := DockGroup{Views: []state.Kind{kind}, Front: kind}
	i, j := d.at(at)
	switch side {
	case dropUp:
		d.Columns[i] = slices.Insert(d.Columns[i], j, made)
	case dropDown:
		d.Columns[i] = slices.Insert(d.Columns[i], j+1, made)
	case dropLeft:
		d.Columns = slices.Insert(d.Columns, i, []DockGroup{made})
	default:
		d.Columns = slices.Insert(d.Columns, i+1, []DockGroup{made})
	}
	d.prune()
	return true
}

// insert puts a view into the group that holds at, before the tab of index there. It reports whether there was something
// to do.
func (d *Dock) insert(kind, at state.Kind, index int) bool {
	moved := d.group(kind) != d.group(at) && d.place(kind, at, dropIn)
	g := d.group(kind)
	if g == nil || !slices.Contains(g.Views, at) {
		return false
	}
	was := slices.Index(g.Views, kind)
	if index > was {
		index-- // it leaves its place first
	}
	if index == was {
		return moved
	}
	g.Views = slices.Insert(slices.Delete(g.Views, was, was+1), index, kind)
	g.Front, d.last = kind, kind
	return true
}

// shift moves a view one step to a side: out of a group of several, else past the group that is next there, else out of
// its column. It reports whether that leads anywhere.
func (d *Dock) shift(kind state.Kind, side dropSide) bool {
	i, j := d.at(kind)
	if i < 0 {
		return false
	}
	column := d.Columns[i]
	if len(column[j].Views) > 1 {
		return d.place(kind, kind, side)
	}
	at := d.next(i, j, side)
	if at == "" && (side == dropLeft || side == dropRight) && len(column) > 1 {
		at = column[max(j-1, 1-j)].Front // a neighbor above or below
	}
	return at != "" && d.place(kind, at, side)
}

// next is the view in front of the group on a side of another one, "" for none. Beside a column that is its last group.
func (d *Dock) next(column, row int, side dropSide) state.Kind {
	switch side {
	case dropUp:
		row--
	case dropDown:
		row++
	case dropLeft, dropRight:
		if column++; side == dropLeft {
			column -= 2
		}
		if column >= 0 && column < len(d.Columns) {
			row = len(d.Columns[column]) - 1
		}
	}
	if column < 0 || column >= len(d.Columns) || row < 0 || row >= len(d.Columns[column]) {
		return ""
	}
	return d.Columns[column][row].Front
}

// joinTabs makes all views the tabs of one group.
func (d *Dock) joinTabs(front state.Kind) {
	d.Columns, d.Widths, d.last = [][]DockGroup{{d.together(front)}}, nil, front
}

// sameViews reports that both have the same views at the same places.
func (d *Dock) sameViews(o *Dock) bool {
	return slices.EqualFunc(d.Columns, o.Columns, func(a, b []DockGroup) bool {
		return slices.EqualFunc(a, b, func(a, b DockGroup) bool { return slices.Equal(a.Views, b.Views) })
	})
}

// clone is a sidebar whose groups can be changed on their own.
func (d *Dock) clone() Dock {
	out := *d
	out.Widths, out.Columns = slices.Clone(d.Widths), make([][]DockGroup, len(d.Columns))
	for i, column := range d.Columns {
		out.Columns[i] = slices.Clone(column)
		for j := range column {
			out.Columns[i][j].Views = slices.Clone(column[j].Views)
		}
	}
	return out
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
