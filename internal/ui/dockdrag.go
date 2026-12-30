package ui

// dragDock gives the second sidebar another size, a double click that of the start.
func (m *Model) dragDock(g Gesture) {
	d, main := &m.side.Dock, m.mainRoom()
	to := d.dragged()
	switch {
	case g.Kind == DoubleClick:
		*to = 0
	case moves(g):
		least, most, _ := d.span(main)
		*to = min(max(d.dragTo(main, g.X, g.Y), least), most)
	default:
		return
	}
	m.dragged(g)
}

// dragTo is the size with the line to the groups at x, y.
func (d *Dock) dragTo(main Rect, x, y int) int {
	switch d.Side {
	case DockLeft:
		return x + 1 - main.X
	case DockTop:
		return y - main.Y
	case DockBottom:
		return main.Y + main.Height - y
	}
	return main.X + main.Width - x
}

// dragged follows a gesture that changed a size, of which only the end is saved.
func (m *Model) dragged(g Gesture) {
	if g.Kind == DragEnd || g.Kind == DoubleClick {
		m.side.save()
	}
	m.relayout()
}

// dragCut moves a line inside the second sidebar, which only changes the two beside it. A double click evens out all
// columns, or all groups of that one.
func (m *Model) dragCut(cut dockCut, g Gesture) {
	d, whole := &m.side.Dock, m.layout().dockAt
	at := above(whole)
	if g.Kind != DoubleClick && !moves(g) || !d.fits(whole) || cut.column >= len(d.Columns) || cut.row >= len(d.Columns[cut.column]) {
		return
	}
	even := g.Kind == DoubleClick
	switch groups := d.Columns[cut.column]; {
	case cut.row > 0:
		shares := moveCut(d.groupHeights(cut.column, at.Height), cut.row, g.Y-at.Y, viewLow)
		for i := range groups {
			if groups[i].Share = shares[i]; even {
				groups[i].Share = 0
			}
		}
	case even:
		d.Widths = nil
	default: // the lines before it count as well
		d.Widths = moveCut(d.columnWidths(at.Width), cut.column, g.X-at.X-cut.column+1, viewLeast)
	}
	m.dragged(g)
}

// moveCut has sizes[i] begin at a place, as far as that leaves it and the one before it their least, and returns the
// shares of all.
func moveCut(sizes []int, i, to, least int) []float64 {
	for _, n := range sizes[:i-1] {
		to -= n
	}
	both := sizes[i-1] + sizes[i]
	sizes[i-1] = min(max(to, least), both-least)
	sizes[i] = both - sizes[i-1]
	return sharesOf(sizes)
}
