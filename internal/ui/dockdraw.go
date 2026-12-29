package ui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// dockItems are the tabs of a group of views and at the right end what changes the size of the one in front and closes
// it. In little width tabs lose their names, the last one first and that of the view in front last.
func (m *Model) dockItems(b dockBox) (out []barItem) {
	tools := []barItem{m.viewOptions(b.Front), {id: "viewclose:" + string(b.Front),
		target: target{kind: onViewClose, action: string(b.Front)}, w: 3, text: " × ", style: look.Current().Button}}
	if m.fitsBoth() {
		tools = slices.Insert(tools, 0, m.sizeButton(b.Front))
	}
	taken := len(tools) - 1 // for the gaps
	for _, it := range tools {
		taken += it.w
	}
	labels, total := make([]string, len(b.Views)), taken
	if b.isLine() {
		total += gripWidth
	}
	for i, k := range b.Views {
		labels[i] = " " + look.Labeled(m.iconStyles(), kindTitle(k)) + " "
		total += m.method.StringWidth(labels[i]) + 1
	}
	shorten := func(i int) {
		if icon := m.iconStyles().Icon(look.ActionIcon(kindTitle(b.Views[i]))); icon != "" && total > b.row.Width {
			short := " " + icon + " "
			total -= m.method.StringWidth(labels[i]) - m.method.StringWidth(short)
			labels[i] = short
		}
	}
	front := slices.Index(b.Views, b.Front)
	for i := len(labels) - 1; i >= 0; i-- {
		if i != front {
			shorten(i)
		}
	}
	shorten(front)
	x, end := 0, b.row.Width-taken
	for i, k := range b.Views {
		style := look.Current().Button
		switch {
		case k == m.viewWithKeys():
			style = look.Current().ButtonAccent
		case i == front:
			style = look.Current().Selected
		}
		w := min(m.method.StringWidth(labels[i]), end-x)
		if w <= 0 {
			break
		}
		out = append(out, barItem{id: "view:" + string(k), target: target{kind: onView, action: string(k)}, x: x, w: w,
			text: labels[i], style: style, icon: true})
		x += w + 1
	}
	if end < 0 {
		return out
	}
	for _, it := range tools {
		it.x = end
		out = append(out, it)
		end += it.w + 1
	}
	return out
}

// drawDock draws the second sidebar and returns the cursor of the view with the keyboard.
func (m *Model) drawDock(c *canvas, l layout) (at *tea.Cursor) {
	for _, b := range l.dock {
		for _, r := range []Rect{b.row, b.at} { // a terminal may be too wide until the server knows the room
			c.ClearArea(uv.Rect(r.X, r.Y, max(r.Width, 0), max(r.Height, 0)))
		}
		if b.row.Height > 0 {
			for _, it := range m.dockItems(b) {
				r := Rect{b.row.X + it.x, b.row.Y, it.w, 1}
				c.text(r.X, r.Y, r.Width, it.text, it.style)
				if it.icon {
					m.markIcons(c, r, look.IconNames()...)
				}
			}
		}
		if b.at.Width <= 0 || b.at.Height <= 0 {
			continue
		}
		if cursor := m.drawArea(c, m.areaView(b.Front), b.Front, b.at, b.Front == m.viewWithKeys()); cursor != nil {
			at = cursor
		}
	}
	return at
}

func (m *Model) placeDockSurfaces(l layout, add func(Surface, target)) {
	if l.edge.Width > 0 {
		add(Surface{ID: "dockedge", Rect: l.edge}, target{kind: onDockEdge})
	}
	for _, line := range l.cuts {
		add(Surface{ID: "dockcut:" + strconv.Itoa(line.cut.column), Rect: line.at}, target{kind: onDockCut, cut: line.cut})
	}
	for _, b := range l.dock {
		add(Surface{ID: "areabody:" + string(b.Front), Rect: b.at}, target{kind: onAreaBody, action: string(b.Front)})
		if b.row.Height == 0 {
			continue
		}
		if b.isLine() {
			add(Surface{ID: "dockrow:" + string(b.Front), Rect: b.row}, b.grip)
		}
		for _, it := range m.dockItems(b) {
			add(Surface{ID: it.id, Rect: Rect{b.row.X + it.x, b.row.Y, it.w, 1}}, it.target)
		}
	}
}

// drawDockLines adds the lines in the rows of the views, where those have no buttons.
func (m *Model) drawDockLines(cells borderCells, l layout) (focused Rect) {
	for _, b := range l.dock {
		if !b.isLine() {
			continue
		}
		if b.Front == m.viewWithKeys() {
			focused = b.row
		}
		from, to := 0, b.row.Width // between the tabs and the buttons
		for _, it := range m.dockItems(b) {
			if it.target.kind == onView {
				from = it.x + it.w
			} else {
				to = min(to, it.x)
			}
		}
		for x := from; x < to; x++ {
			cells[point{b.row.X + x, b.row.Y}] = lineLeft | lineRight
		}
	}
	return focused
}

// dockGesture handles the tabs and the lines of the second sidebar.
func (m *Model) dockGesture(t target, g Gesture) {
	kind := state.Kind(t.action)
	switch {
	case t.kind == onDockEdge:
		m.dragDock(g)
	case t.kind == onDockCut:
		m.dragCut(t.cut, g)
	case t.kind == onView && g.Kind == DragCancel:
		m.endTabDrag()
	case t.kind == onView && moves(g):
		m.dragView(kind, g.X, g.Y)
		if g.Kind == DragEnd {
			m.dropView(kind)
		}
	case !clicked(g):
	case t.kind == onViewClose:
		m.closeView(kind)
	case t.kind == onViewSize:
		m.openArea(kind)
		m.toggleFullWidth()
	case t.kind == onViewOptions:
		m.viewMenu(kind, g.X, g.Y)
	default:
		m.openArea(kind)
	}
}

// areaAt is the area that a surface stands for, nil for one this version does not know.
func (m *Model) areaAt(t target) *areaTab {
	if t.action != "" {
		return m.areaView(state.Kind(t.action))
	}
	return m.areaByID(t.id)
}

// areaRect is where an area is on the screen.
func (m *Model) areaRect(a *areaTab) Rect {
	l := m.layout()
	for _, b := range l.dock {
		if a.docked() && b.Front == a.Kind {
			return b.at
		}
	}
	for _, g := range l.groups {
		if g.tab != nil && g.tab.ID == a.tab {
			return g.at
		}
	}
	return Rect{}
}
