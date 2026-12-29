// The lines between groups, their junctions and where a border is dragged follow render_pane_borders of herdr
// (src/ui/panes.rs) and split_hit_rect (src/server/client_shell.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// group is a group of tabs on the screen, which the server calls a stack. placeGroups alone says where they are;
// drawing, the mouse and the focus read it from the layout.
type group struct {
	id     state.ID
	tab    *state.Tab // the active one
	active bool
	keys   bool // has the keyboard, which a view of the second sidebar may have instead
	row    Rect // of its tabs, empty if it has none in view
	at     Rect // the room for the tab
	// The row of the first group begins with the button of a hidden sidebar, that of the last one, at the upper right,
	// ends with the toolbar.
	first, last bool
	// Of the last row the tabs have the first tabs columns. The toolbar counts with tools columns, what the row has
	// without the second sidebar, so that opening that moves no button.
	tabs, tools int
	border      *state.Border // that its row is, nil at the top
	edge        bool          // its row is the line below a second sidebar at the top
	room        Rect          // what the split of border divides
	corner      *group        // set for the row with the tabs of all groups: the one whose toolbar it has
}

// isLine reports that the row of the group is a line to drag.
func (g group) isLine() bool { return g.border != nil || g.edge }

// toolRow is the row that ends with the toolbar.
func (l *layout) toolRow() Rect {
	if l.head.Height > 0 {
		return l.head
	}
	return l.row
}

// groupLine is the line between groups side by side.
type groupLine struct {
	border   state.Border
	at, room Rect
}

// active is the group that has the focus, nil if it is unknown.
func (l *layout) active() *group {
	for i := range l.groups {
		if l.groups[i].active {
			return &l.groups[i]
		}
	}
	return nil
}

func (l layout) group(id state.ID) *group {
	for i := range l.groups {
		if l.groups[i].id == id {
			return &l.groups[i]
		}
	}
	return nil
}

// here is the room of the active group.
func (l *layout) here() Rect {
	if g := l.active(); g != nil && !l.covered {
		return g.at
	}
	return l.panes
}

func (m *Model) hasStack(id state.ID) bool {
	sp := m.space()
	if sp == nil {
		return false
	}
	for _, st := range sp.Stacks() {
		if st.ID == id {
			return true
		}
	}
	return false
}

// inPanes is the place on the screen of r, a part of the space, as far as it is in view. What reaches the edge of the
// space reaches that of the panes, whatever size the server knows.
func (l layout) inPanes(sp *state.Space, r state.Rect) Rect {
	right, bottom := l.panes.X+l.panes.Width, l.panes.Y+l.panes.Height
	out := within(l.panes, r)
	out.X, out.Y = min(out.X, right), min(out.Y, bottom)
	if r.X+r.W < sp.Cols {
		right = min(right, l.panes.X+r.X+r.W)
	}
	if r.Y+r.H < sp.Rows {
		bottom = min(bottom, l.panes.Y+r.Y+r.H)
	}
	out.Width, out.Height = max(right-out.X, 0), max(bottom-out.Y, 0)
	return out
}

// placeGroups places the groups of the space in l, their rows and the lines between them. Where one shows alone, only
// the active one is there.
func (m *Model) placeGroups(l *layout) {
	l.groups, l.lines = nil, nil
	sp, current := m.client.Tab()
	if sp == nil {
		row := l.toolRow()
		l.groups = []group{{row: row, at: l.panes, first: true, last: true, tabs: l.panes.Width, tools: row.Width}}
		return
	}
	alone := sp.Alone() || m.narrow()
	corner, keys := -1, m.viewWithKeys() == ""
	for _, st := range sp.Stacks() {
		if alone {
			if st.ID != current.Stack {
				continue
			}
			st.Rect = state.Rect{W: sp.Cols, H: sp.Rows}
			st.Content = st.Rect
		}
		g := group{id: st.ID, active: st.ID == current.Stack, at: l.inPanes(sp, st.Content)}
		g.keys = g.active && keys
		_, g.tab = m.tab(m.client.ActiveTab(st.ID))
		if y := l.panes.Y + st.Rect.Y; st.Rect.Y == 0 {
			g.row = Rect{g.at.X, l.row.Y, g.at.Width, l.row.Height}
			g.first, g.edge = st.Rect.X == 0, l.head.Height > 0
			if g.at.Width > 0 && (corner < 0 || g.at.X > l.groups[corner].at.X) {
				corner = len(l.groups)
			}
		} else if st.Rect.H > 1 && y < l.panes.Y+l.panes.Height {
			g.row = Rect{g.at.X, y, g.at.Width, 1}
		}
		l.groups = append(l.groups, g)
	}
	if corner >= 0 {
		l.giveToolbar(sp, corner)
	}
	if !alone {
		m.placeLines(l, sp)
	}
}

// giveToolbar has the row of the group at the upper right go on up to the right edge of the screen, with the toolbar at
// its end. Under a second sidebar at the top the toolbar stays above that, in a row without tabs.
func (l *layout) giveToolbar(sp *state.Space, corner int) {
	g := &l.groups[corner]
	last := *g
	last.last, last.row.Width = true, max(l.main.X+l.main.Width-g.row.X, 0)
	last.tabs, last.tools = g.at.Width, last.row.Width
	if l.head.Height > 0 {
		for i := range l.groups {
			l.groups[i].first = false
		}
		l.groups = append(l.groups, group{row: l.head, first: true, last: true, tools: l.head.Width, corner: &last})
		return
	}
	if l.dockAt.Width > 0 && l.dockAt.X > g.row.X {
		last.tools = l.main.Width - columnIn(sp, g.id, l.main.Width)
	}
	*g = last
}

// columnIn is where the content of a stack would begin in a space of cols columns.
func columnIn(sp *state.Space, stack state.ID, cols int) int {
	wide := *sp
	wide.Cols = cols
	for _, st := range wide.Stacks() {
		if st.ID == stack {
			return st.Content.X
		}
	}
	return 0
}

// placeLines finds what moves the borders between groups: the lines between those side by side, and the rows of those
// below others.
func (m *Model) placeLines(l *layout, sp *state.Space) {
	for _, b := range sp.Borders() {
		room := within(l.panes, b.Area)
		if b.Side == state.Down {
			for i := range l.groups {
				g := &l.groups[i]
				if g.row.Width > 0 && g.row.Y == l.panes.Y+b.Pos && g.row.X >= room.X && g.row.X < room.X+room.Width {
					g.border, g.room = &b, room
				}
			}
			continue
		}
		at := l.inPanes(sp, state.Rect{X: b.Pos - 1, Y: b.Area.Y, W: 1, H: b.Area.H})
		if b.Area.Y == 0 && l.row.Height > 0 {
			at.Y, at.Height = l.row.Y, at.Height+1
		}
		if at.Width > 0 && at.Height > 0 {
			l.lines = append(l.lines, groupLine{b, at, room})
		}
	}
}

// placeRows makes the rows of the groups and the lines between groups react to the mouse.
func (m *Model) placeRows(l layout, add func(Surface, target)) {
	for _, line := range l.lines {
		add(Surface{ID: "line:" + string(line.border.Stack), Rect: line.at},
			target{kind: onBorder, border: line.border, room: line.room})
	}
	for _, g := range l.groups {
		if g.row.Width <= 0 || g.row.Height <= 0 {
			continue
		}
		free := target{kind: onRow, stack: g.id}
		if g.border != nil {
			free = target{kind: onBorder, border: *g.border, room: g.room, stack: g.id}
		}
		if g.edge {
			free = target{kind: onDockEdge, stack: g.id}
		}
		add(Surface{ID: "row:" + string(g.id), Rect: g.row}, free)
		for _, it := range m.bar(g) {
			add(Surface{ID: it.id, Rect: Rect{g.row.X + it.x, g.row.Y, it.w, 1}}, it.target)
		}
	}
}

// drawRows draws the rows of the groups with the lines between groups, and returns the cursor of a name being edited.
func (m *Model) drawRows(c *canvas, l layout) (field *tea.Cursor) {
	cells := borderCells{}
	var focused Rect
	for _, g := range l.groups {
		if g.row.Height <= 0 {
			continue
		}
		end, at := m.drawRow(c, g)
		if at != nil {
			field = at
		}
		if !g.isLine() {
			continue
		}
		if g.keys {
			focused = g.row
		}
		for x := end; x < g.row.X+g.row.Width; x++ {
			cells[point{x, g.row.Y}] = lineLeft | lineRight
		}
	}
	if row := m.drawDockLines(cells, l); row.Width > 0 {
		focused = row
	}
	for _, line := range l.lines {
		cells.divide(line.at)
	}
	for _, line := range l.cuts {
		cells.divide(line.at)
	}
	if l.edge.Width > 0 {
		cells.divide(l.edge)
	}
	for p, cell := range cells {
		style := look.Current().Frame
		if focused.contains(p.x, p.y) {
			style = look.Current().Focus
		}
		c.SetCell(p.x, p.y, &uv.Cell{Content: lineSymbols[cell], Width: 1, Style: style})
	}
	m.drawTabDrop(c)
	return field
}

// borderCell are the directions in which the line of a cell runs.
type borderCell uint8

const (
	lineUp borderCell = 1 << iota
	lineDown
	lineLeft
	lineRight
)

var lineSymbols = [16]string{
	lineUp: "│", lineDown: "│", lineUp | lineDown: "│",
	lineLeft: "─", lineRight: "─", lineLeft | lineRight: "─",
	lineDown | lineRight: "╭", lineDown | lineLeft: "╮", lineUp | lineRight: "╰", lineUp | lineLeft: "╯",
	lineUp | lineDown | lineRight: "├", lineUp | lineDown | lineLeft: "┤",
	lineDown | lineLeft | lineRight: "┬", lineUp | lineLeft | lineRight: "┴",
	lineUp | lineDown | lineLeft | lineRight: "┼",
}

type point struct{ x, y int }

type borderCells map[point]borderCell

// divide adds the line at, one column wide, and joins it with those that run into it.
func (cells borderCells) divide(at Rect) {
	for i := range at.Height {
		p := point{at.X, at.Y + i}
		cell := lineDown | cells[p]
		if i > 0 {
			cell |= lineUp
		}
		if cells[point{p.x - 1, p.y}]&lineRight != 0 {
			cell |= lineLeft
		}
		if cells[point{p.x + 1, p.y}]&lineLeft != 0 {
			cell |= lineRight
		}
		cells[p] = cell
	}
	if below := (point{at.X, at.Y + at.Height}); cells[below] != 0 {
		cells[below] |= lineUp
	}
}
