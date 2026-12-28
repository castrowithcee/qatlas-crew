package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// dockBox is a group of views on the screen.
type dockBox struct {
	DockGroup
	row Rect // of its tabs, empty in the narrow view
	at  Rect // of the view in front
}

// dockWidth is that of the second sidebar beside the groups, 0 where it is not there.
func (m *Model) dockWidth() int {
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
	return m.side.Dock.width(m.width - m.sideWidth())
}

// giveDock leaves w columns at the right of the panes to the second sidebar. The row at the top goes on over it.
func (l *layout) giveDock(w int) {
	if w > 0 {
		l.panes.Width -= w
		l.edge = Rect{l.panes.X + l.panes.Width, l.panes.Y, 1, l.panes.Height}
	}
}

// placeDock says where the views are: beside the groups, or the one with the keyboard in their place.
func (m *Model) placeDock(l *layout) {
	if l.edge.Width > 0 && !m.large() {
		x := l.edge.X + 1
		at := Rect{x, l.edge.Y, max(l.row.X+l.row.Width-x, 0), l.edge.Height}
		l.dock = []dockBox{newDockBox(m.side.Dock.Columns[0][0], at)}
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
	l.edge = Rect{}
	l.panes.X, l.panes.Width = l.row.X, l.row.Width
	l.groups = []group{m.spaceRow(l)}
	l.dock = []dockBox{newDockBox(*m.side.Dock.group(k), l.panes)}
}

func newDockBox(g DockGroup, at Rect) dockBox {
	b := dockBox{DockGroup: g, row: at, at: at}
	b.row.Height = min(at.Height, 1)
	b.at.Y, b.at.Height = at.Y+b.row.Height, at.Height-b.row.Height
	return b
}

// dockItems are the tabs of a group of views and at the right end what changes the size of the one in front and closes
// it. In little width tabs lose their names, the last one first and that of the view in front last.
func (m *Model) dockItems(b dockBox) (out []barItem) {
	tools := []barItem{{id: "viewclose:" + string(b.Front), target: target{kind: onViewClose, action: string(b.Front)},
		w: 3, text: " × ", style: look.Current().Button}}
	if m.fitsBoth() {
		tools = slices.Insert(tools, 0, m.sizeButton())
	}
	taken := len(tools) - 1 // for the gaps
	for _, it := range tools {
		taken += it.w
	}
	labels, total := make([]string, len(b.Views)), taken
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
	for _, b := range l.dock {
		add(Surface{ID: "areabody:" + string(b.Front), Rect: b.at}, target{kind: onAreaBody, action: string(b.Front)})
		if b.row.Height > 0 {
			for _, it := range m.dockItems(b) {
				add(Surface{ID: it.id, Rect: Rect{b.row.X + it.x, b.row.Y, it.w, 1}}, it.target)
			}
		}
	}
}

// dockGesture handles the tabs and the edge of the second sidebar.
func (m *Model) dockGesture(t target, g Gesture) {
	kind := state.Kind(t.action)
	switch {
	case t.kind == onDockEdge:
		m.dragDock(g)
	case !clicked(g):
	case t.kind == onViewClose:
		m.closeView(kind)
	case t.kind == onViewSize:
		m.toggleFullWidth()
	default:
		m.openArea(kind)
	}
}

// dragDock gives the second sidebar another width, a double click that of the start.
func (m *Model) dragDock(g Gesture) {
	l := m.layout()
	switch {
	case g.Kind == DoubleClick:
		m.side.Dock.Width = 0
	case moves(g):
		m.side.Dock.Width = min(max(l.row.X+l.row.Width-g.X, dockLeast), l.row.Width-dockBeside)
	default:
		return
	}
	if g.Kind == DragEnd || g.Kind == DoubleClick {
		m.side.save()
	}
	m.relayout()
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
