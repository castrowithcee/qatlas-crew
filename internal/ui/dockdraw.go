package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// dockItems are the row of a group of views: its tabs, the one in front with its name and the sign that closes it, then
// in one group the views that are not open, and at the right end what changes the size of the one in front.
func (m *Model) dockItems(b dockBox) []barItem {
	tools := []barItem{m.viewOptions(b.Front)}
	if m.fitsBoth() && b.Front != kindPrompt {
		tools = slices.Insert(tools, 0, m.sizeButton(b.Front))
	}
	room := b.row.Width
	if b.isLine() {
		room -= gripWidth
	}
	tabs := m.dockTabs(b, true)
	if rowEnd(tabs)+1+toolsWidth(tools) > room {
		tabs = m.dockTabs(b, false)
	}
	// A view is worth more than these, which the menu of a tab and the keys offer too.
	for len(tools) > 0 && rowEnd(tabs)+1+toolsWidth(tools) > room {
		tools = tools[1:]
	}
	x := b.row.Width - toolsWidth(tools)
	for _, it := range tools {
		it.x = x
		tabs = append(tabs, it)
		x += it.w + 1
	}
	return clipped(tabs, b.row.Width)
}

func rowEnd(items []barItem) int {
	if len(items) == 0 {
		return 0
	}
	return items[len(items)-1].x + items[len(items)-1].w
}

func toolsWidth(tools []barItem) (width int) {
	for _, it := range tools {
		width += it.w + 1
	}
	return max(width-1, 0)
}

// dockTabs lays out the left end of the row of a group, with the name of the view in front if named.
func (m *Model) dockTabs(b dockBox, named bool) (out []barItem) {
	x := 0
	add := func(it barItem) {
		it.x = x
		out = append(out, it)
		x += it.w + 1
	}
	for _, k := range b.Views {
		front, keys := k == b.Front, k == m.viewWithKeys()
		style := look.Current().Button
		switch {
		case keys:
			style = look.Current().ButtonAccent
		case front:
			style = look.Current().Selected
		}
		tab := m.viewTab("view:"+string(k), k, target{kind: onView, action: string(k)}, named && front)
		tab.style = style
		if keys { // the count has no color of its own on the accent
			tab.count = ""
		}
		add(tab)
		if front {
			x-- // the sign is part of the tab
			add(barItem{id: "viewclose:" + string(k), target: target{kind: onViewClose, action: string(k)}, w: 3,
				text: " × ", style: style})
		}
	}
	for _, k := range m.closedViews(b) {
		closed := m.viewTab("area:"+string(k), k, target{kind: onArea, action: string(k)}, false)
		closed.style = look.Current().Quiet
		add(closed)
	}
	return out
}

// viewTab is the icon of a view with the number of changes for git, and its name if named or where there are no icons.
func (m *Model) viewTab(id string, kind state.Kind, t target, named bool) barItem {
	title, count := kindTitle(kind), m.viewCount(kind)
	label := m.iconStyles().Icon(look.ActionIcon(title))
	switch {
	case label == "":
		label = title
	case named:
		label += " " + title
	default:
		t.tip = iconTip(title)
	}
	text := " " + strings.TrimSpace(label+" "+count) + " "
	return barItem{id: id, target: t, w: m.method.StringWidth(text), text: text, count: count, icon: true}
}

// closedViews are the views that are not open, if the row of b is the one that lists them: that of the first group of
// the last column.
func (m *Model) closedViews(b dockBox) []state.Kind {
	columns := m.side.Dock.Columns
	if len(columns) == 0 || !slices.Contains(b.Views, columns[len(columns)-1][0].Front) {
		return nil
	}
	return slices.DeleteFunc(m.offered(), m.side.Dock.holds)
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
				if it.count != "" && it.w == m.method.StringWidth(it.text) {
					c.tint(r.X+r.Width-1-len(it.count), r.Y, len(it.count), look.Current().Working)
				}
			}
		}
		if b.at.Width <= 0 || b.at.Height <= 0 {
			continue
		}
		if b.Front == kindPrompt {
			m.drawPromptHint(c, b.at) // the editor is drawn over it
			continue
		}
		if cursor := m.drawArea(c, m.areaView(b.Front), b.Front, b.at, b.Front == m.viewWithKeys()); cursor != nil {
			at = cursor
		}
	}
	m.drawFold(c, l.fold)
	return at
}

func (m *Model) placeDockSurfaces(l layout, add func(Surface, target)) {
	if l.edge.Width > 0 {
		add(Surface{ID: "dockedge", Rect: l.edge}, target{kind: onDockEdge})
	}
	for _, line := range l.cuts {
		add(Surface{ID: "dockcut:" + strconv.Itoa(line.cut.column), Rect: line.at}, target{kind: onDockCut, cut: line.cut})
	}
	if l.fold.Height > 0 {
		add(Surface{ID: "dockfold", Rect: l.fold}, target{kind: onDockFold})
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
			if it.target.kind == onViewSize || it.target.kind == onViewOptions {
				to = min(to, it.x)
			} else {
				from = max(from, it.x+it.w)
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
	case t.kind == onDockFold:
		m.toggleDock()
	case t.kind == onViewClose:
		m.closeView(kind)
	case t.kind == onViewSize:
		m.openArea(kind)
		m.toggleFullWidth()
	case t.kind == onViewOptions:
		m.viewMenu(kind, g.X, g.Y)
	default:
		m.openArea(kind)
		if kind == kindPrompt && !m.promptRoom() {
			m.editHere()
		}
	}
}

// areaAt is the area that a surface stands for, nil for one this version does not know.
func (m *Model) areaAt(t target) *areaTab {
	if t.area != nil {
		return t.area
	}
	if t.action != "" {
		return m.areaView(state.Kind(t.action))
	}
	return m.areaByID(t.id)
}

// areaRect is where an area is on the screen.
func (m *Model) areaRect(a *areaTab) Rect {
	l := m.layout()
	for _, b := range l.files {
		if a.files != nil && m.files.panes[b.pane].front() == a {
			return b.at
		}
	}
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
