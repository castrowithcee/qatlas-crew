package ui

import (
	"math"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// dockLeast is the least width of the second sidebar beside the groups, with the line between them, and dockLow its
	// least height above or below them.
	dockLeast, dockLow = 30, 6
	// dockBeside is the least width the groups keep beside it, dockAbove the least height under their row.
	dockBeside, dockAbove = 40, 8
	// dockShare is its width in percent of the room for both, until the user drags it, dockHigh its height. With several
	// columns each asks for dockColumn, up to dockWide.
	dockShare, dockHigh, dockColumn, dockWide = 34, 40, 22, 66
	// viewLeast and viewLow are the least width and height of a group of views, with its tabs, beside others.
	viewLeast, viewLow = 24, 5
)

// flat reports that the sidebar stands above or below the groups.
func (d *Dock) flat() bool { return d.Side == DockTop || d.Side == DockBottom }

// needs is the least width and height that shows the groups of the sidebar beside each other, above the button that
// collapses it.
func (d *Dock) needs() (width, height int) {
	for _, column := range d.Columns {
		height = max(height, len(column)*viewLow+1)
	}
	return len(d.Columns)*(viewLeast+1) - 1, height
}

// span is the size of the sidebar in main, which has the row at the top: its least and most, and the one it has until
// the user drags it. There is no room for it beside the groups if most is below least.
func (d *Dock) span(main Rect) (least, most, usual int) {
	width, height := d.needs()
	if d.flat() {
		room := main.Height - 1 // the row of the groups
		least, most, usual = max(dockLow, height), room-dockAbove, room*dockHigh/100
		if least > most {
			least = dockLow
		}
		return least, most, usual
	}
	share := max(dockShare, min(dockColumn*len(d.Columns), dockWide))
	least, most = max(dockLeast, width+1), main.Width-dockBeside
	if least > most { // they show as tabs
		least, share = dockLeast, dockShare
	}
	return least, most, main.Width * share / 100
}

// size is the width of the sidebar beside the groups in main, or its height above or below them, 0 without views and
// where there is no room for both.
func (d *Dock) size(main Rect) int {
	least, most, size := d.span(main)
	if len(d.Columns) == 0 || least > most {
		return 0
	}
	if dragged := *d.dragged(); dragged > 0 {
		size = dragged
	}
	return min(max(size, least), most)
}

// room is the size of the sidebar as it shows in main, 0 while it is collapsed. size is also that of a collapsed one.
func (d *Dock) room(main Rect) int {
	if d.Folded {
		return 0
	}
	return d.size(main)
}

// above is the part of the sidebar's room that the views have, over the button that collapses it.
func above(at Rect) Rect {
	if at.Height > 1 {
		at.Height--
	}
	return at
}

// dragged is the size the user gave the sidebar at its side.
func (d *Dock) dragged() *int {
	if d.flat() {
		return &d.Height
	}
	return &d.Width
}

// inside is the room for the views in a sidebar of that size in main.
func (d *Dock) inside(main Rect, size int) Rect {
	at := main
	switch d.Side {
	case DockLeft:
		at.Width = size - 1
	case DockTop:
		at.Height = size
	case DockBottom:
		at.Y, at.Height = main.Y+main.Height-size, size
	default:
		at.X, at.Width = main.X+main.Width-size+1, size-1
	}
	return at
}

// fits reports that the groups of the sidebar show beside each other in a room.
func (d *Dock) fits(room Rect) bool {
	width, height := d.needs()
	return room.Width >= width && room.Height >= height
}

func (d *Dock) columnWidths(room int) []int {
	shares := d.Widths
	if shares == nil {
		shares = make([]float64, len(d.Columns))
	}
	return spread(shares, room-len(shares)+1, viewLeast)
}

func (d *Dock) groupHeights(column, room int) []int {
	shares := make([]float64, len(d.Columns[column]))
	for i, g := range d.Columns[column] {
		shares[i] = g.Share
	}
	return spread(shares, room, viewLow)
}

// spread divides room by shares, 0 being 1, but gives nobody less than least as long as there is enough. It undoes
// sharesOf.
func spread(shares []float64, room, least int) []int {
	total := 0.0
	for _, s := range shares {
		total += orOne(s)
	}
	out, sum, end := make([]int, len(shares)), 0.0, 0
	for i, s := range shares {
		sum += orOne(s)
		next := int(math.Round(float64(room) * sum / total))
		out[i], end = next-end, next
	}
	for {
		small, big := 0, 0
		for i, n := range out {
			if n < out[small] {
				small = i
			}
			if n > out[big] {
				big = i
			}
		}
		if out[small] >= least || out[big] <= least {
			return out
		}
		out[small]++
		out[big]--
	}
}

func orOne(share float64) float64 {
	if share == 0 {
		return 1
	}
	return share
}

// sharesOf are the shares that stand for sizes, 1 on average, so that a new group gets as much as the others have.
func sharesOf(sizes []int) []float64 {
	total := 0
	for _, n := range sizes {
		total += n
	}
	out := make([]float64, len(sizes))
	for i, n := range sizes {
		out[i] = float64(n*len(sizes)) / float64(max(total, 1))
	}
	return out
}

// dockCut is a line inside the second sidebar: at the left of a column, or with a row above that group of it.
type dockCut struct{ column, row int }

// dockLine is such a line between columns on the screen.
type dockLine struct {
	cut dockCut
	at  Rect
}

// dockBox is a group of views on the screen.
type dockBox struct {
	DockGroup
	row  Rect   // of its tabs, empty in the narrow view
	at   Rect   // of the view in front
	grip target // what dragging its row moves, if it is a line
}

func newDockBox(g DockGroup, at Rect) dockBox {
	b := dockBox{DockGroup: g, row: at, at: at}
	b.row.Height = min(at.Height, 1)
	b.at.Y, b.at.Height = at.Y+b.row.Height, at.Height-b.row.Height
	return b
}

func (b dockBox) whole() Rect { return Rect{b.row.X, b.row.Y, b.row.Width, b.row.Height + b.at.Height} }

// isLine reports that the row of the group is a line to drag.
func (b dockBox) isLine() bool { return b.grip.kind == onDockEdge || b.grip.kind == onDockCut }

// dockSize is the width of the second sidebar beside the groups, or its height above or below them, 0 where it is not there.
func (m *Model) dockSize() int {
	if m.large() {
		return 0
	}
	return m.dockRoom()
}

// dockRoom is what the groups leave to the second sidebar, also while a view in full width covers both.
func (m *Model) dockRoom() int {
	if m.full || m.narrow() || m.areas.make == nil || m.dock.large && !m.dock.beside {
		return 0
	}
	return m.side.Dock.room(m.mainRoom())
}

// mainRoom is the room for the groups and the second sidebar in the wide view.
func (m *Model) mainRoom() Rect {
	return wideArrange(m.width, m.height, m.sideWidth(), m.side.statusLine()).main
}

// giveDock leaves the second sidebar its room of the main one.
func (l *layout) giveDock(d *Dock, size int) {
	if size == 0 {
		return
	}
	l.dockAt = d.inside(l.main, size)
	switch d.Side {
	case DockLeft:
		l.edge = Rect{l.main.X + size - 1, l.main.Y, 1, l.main.Height}
		l.row.X, l.row.Width = l.row.X+size, l.row.Width-size
		l.panes.X, l.panes.Width = l.row.X, l.row.Width
	case DockTop:
		l.row.Y += size
		l.panes.Y, l.panes.Height = l.row.Y+1, l.panes.Height-size
	case DockBottom:
		l.panes.Height -= size
	default:
		l.row.Width, l.panes.Width = l.row.Width-size, l.panes.Width-size
		l.edge = Rect{l.row.X + l.row.Width, l.main.Y, 1, l.main.Height}
	}
}

// placeDock says where the views are: beside the groups, or the one with the keyboard in their place.
func (m *Model) placeDock(l *layout) {
	if l.dockAt.Width > 0 && !m.large() {
		m.placeViews(l)
		return
	}
	k := m.viewWithKeys()
	if k == "" {
		return
	}
	l.covered, l.lines = true, nil
	if m.narrow() {
		at := l.panes
		if l.foot.Height > 0 {
			at.Height = l.foot.Y - at.Y
		}
		l.groups, l.dock = nil, []dockBox{{DockGroup: DockGroup{Front: k}, at: at}}
		return
	}
	all := m.spaceRow(l.main)
	l.edge, l.dockAt = Rect{}, Rect{}
	l.row, l.panes = all.row, l.main
	l.panes.Y, l.panes.Height = l.panes.Y+l.row.Height, l.panes.Height-l.row.Height
	l.groups = []group{all}
	l.dock = []dockBox{newDockBox(m.side.Dock.together(k), l.panes)}
}

// placeViews places the groups of views in the second sidebar and the lines between them. Where they have no room beside
// each other, all views are tabs of one group.
func (m *Model) placeViews(l *layout) {
	d, at := &m.side.Dock, above(l.dockAt)
	l.fold = Rect{at.X, at.Y + at.Height, at.Width, l.dockAt.Height - at.Height}
	edge := target{}
	if d.Side == DockBottom {
		edge = target{kind: onDockEdge}
	}
	if !d.fits(l.dockAt) {
		front := m.viewWithKeys()
		if front == "" {
			front = d.lead()
		}
		b := newDockBox(d.together(front), at)
		b.grip = edge
		l.dock = []dockBox{b}
		return
	}
	x := at.X
	for i, w := range d.columnWidths(at.Width) {
		if i > 0 {
			l.cuts = append(l.cuts, dockLine{dockCut{column: i}, Rect{x, at.Y, 1, at.Height}})
			x++
		}
		y, grip := at.Y, edge
		for j, h := range d.groupHeights(i, at.Height) {
			if j > 0 {
				grip = target{kind: onDockCut, cut: dockCut{i, j}}
			}
			b := newDockBox(d.Columns[i][j], Rect{x, y, w, h})
			b.grip = grip
			l.dock = append(l.dock, b)
			y += h
		}
		x += w
	}
}

// nextBox is the group of views that lies next to a place in a direction, nil if there is none: of those as near the one
// with the view last, else that with the longest side there.
func nextBox(boxes []dockBox, from Rect, d state.Direction, last state.Kind) (next *dockBox) {
	var near, long int
	for i := range boxes {
		b := &boxes[i]
		at := b.whole()
		across, along := shared(from.Y, from.Height, at.Y, at.Height), 0
		switch d {
		case state.Left:
			along = from.X - at.X - at.Width
		case state.Right:
			along = at.X - from.X - from.Width
		case state.Up:
			along, across = from.Y-at.Y-at.Height, shared(from.X, from.Width, at.X, at.Width)
		default:
			along, across = at.Y-from.Y-from.Height, shared(from.X, from.Width, at.X, at.Width)
		}
		if along < 0 || across <= 0 {
			continue
		}
		if b.Front == last {
			across = math.MaxInt
		}
		if next == nil || along < near || along == near && across > long {
			next, near, long = b, along, across
		}
	}
	return next
}

// shared is how much two stretches have in common.
func shared(a, size, b, other int) int { return min(a+size, b+other) - max(a, b) }
