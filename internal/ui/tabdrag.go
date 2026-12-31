// Where a dragged tab goes and the mark that shows it follow herdr
// (src/client/shell/mouse.rs and tabs.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// tabDrop is where a dragged tab would go: before the tab of index, or at the
// end, marked at x, y of the screen. It counts the tabs of the group.
type tabDrop struct{ index, x, y int }

// shownTab is a tab of a row with the columns it takes on the screen.
type shownTab struct{ index, from, to int }

// shownTabs lists the tabs in the row of a group and the columns of its arrows,
// -1 where the row does not overflow.
func (m *Model) shownTabs(g group, all []*state.Tab) (tabs []shownTab, prev, next int) {
	prev, next = -1, -1
	for _, it := range m.bar(g) {
		from := g.row.X + it.x
		switch it.target.kind {
		case onPrev:
			prev = from + it.w
		case onNext:
			next = from
		case onTab, onClose, onRename:
			i := slices.IndexFunc(all, func(t *state.Tab) bool { return t.ID == it.target.id })
			if n := len(tabs); n > 0 && tabs[n-1].index == i {
				tabs[n-1].to = from + it.w
			} else {
				tabs = append(tabs, shownTab{i, from, from + it.w})
			}
		}
	}
	return tabs, prev, next
}

// tabSlot returns where a tab of a group dropped at x, y would go, nil outside
// its row.
func (m *Model) tabSlot(stack state.ID, x, y int) *tabDrop {
	sp, l := m.space(), m.layout()
	g := l.group(stack)
	if sp == nil || g == nil || g.all || !g.row.contains(x, y) {
		return nil
	}
	all := sp.StackTabs(stack)
	tabs, prev, next := m.shownTabs(*g, all)
	if len(tabs) == 0 {
		return nil
	}
	return dropMark(g.row, tabs, prev, next, len(all), x, y)
}

// dropMark is the gap between count tabs of a row, of which tabs show, that is closest to x, y in it.
func dropMark(row Rect, tabs []shownTab, prev, next, count, x, y int) *tabDrop {
	index := dropIndex(tabs, x, prev, next, count)
	first, last := tabs[0], tabs[len(tabs)-1]
	col := last.to
	switch at := slices.IndexFunc(tabs, func(t shownTab) bool { return t.index == index }); {
	case index == 0 && first.index > 0:
		col = prev
	case at == 0:
		col = first.from
	case at > 0:
		col = tabs[at].from - 1
	case index >= count && last.index+1 < count:
		col = next - 1
	}
	return &tabDrop{index, min(col, row.X+row.Width-1), y}
}

// dropIndex is the gap between count tabs that x is closest to. An arrow of an
// overflowing row stands for that end of all tabs.
func dropIndex(tabs []shownTab, x, prev, next, count int) int {
	first, last := tabs[0], tabs[len(tabs)-1]
	switch {
	case prev >= 0 && x < prev:
		return 0
	case next >= 0 && x >= next:
		return count
	case x <= first.from:
		return first.index
	}
	for _, t := range tabs {
		switch {
		case x < t.from+(t.to-t.from)/2:
			return t.index
		case x < t.to:
			return t.index + 1
		}
	}
	return last.index + 1
}

// moveTab puts a tab into the gap before the tab of index in its group.
func (m *Model) moveTab(id state.ID, index int) {
	sp, t := m.tab(id)
	if t == nil {
		return
	}
	tabs, from := sp.StackTabs(t.Stack), slices.Index(sp.Tabs, t)
	if index < len(tabs) {
		index = slices.Index(sp.Tabs, tabs[index])
	} else {
		index = slices.Index(sp.Tabs, tabs[len(tabs)-1]) + 1
	}
	if index > from {
		index-- // it leaves its place first
	}
	if index != from {
		m.client.Act(api.MethodTabMove, api.TabMove{ID: id, Space: sp.ID, Index: index})
	}
}

// tabAim is the tab being dragged and where the pointer has taken it.
type tabAim struct {
	tab   state.ID   // for an agent its mirror, "" if it has none yet
	agent bool       // it is an agent of the sidebar
	view  state.Kind // it is this view of the second sidebar and no tab of the space
	among viewScene  // where that was taken
	x, y  int
	left  bool // it was clearly taken out of its row, not just nudged by a click
}

// dragTab follows a dragged tab: into the row of a group, or over its tiles.
func (m *Model) dragTab(id state.ID, x, y int) {
	_, drop := m.rowSlot(x, y)
	left := m.aim != nil && m.aim.left
	if _, t := m.tab(id); t != nil {
		if g := m.layout().group(t.Stack); g != nil && (y < g.row.Y-1 || y > g.row.Y+1) {
			left = true
		}
	}
	m.aim, m.tabDrop, m.dirty = &tabAim{tab: id, x: x, y: y, left: left}, drop, true
}

func (m *Model) endTabDrag() { m.aim, m.tabDrop, m.dirty = nil, nil, true }

// escapeDrag has esc abandon a dragged tab or dragged files.
func (m *Model) escapeDrag(k tea.Key) bool {
	if m.aim == nil && m.filesDrag == nil || k.Code != tea.KeyEscape {
		return false
	}
	for _, g := range m.router.Cancel() {
		m.gesture(g)
	}
	return true
}

// dragWheel reports the wheel turned while a tab is dragged, which nothing gets.
func (m *Model) dragWheel(ev Event) bool { return m.aim != nil && ev.Kind == Wheel }

// rowSlot is the place in the row of a group that x, y is at, with that group.
func (m *Model) rowSlot(x, y int) (state.ID, *tabDrop) {
	for _, g := range m.layout().groups {
		if drop := m.tabSlot(g.id, x, y); drop != nil {
			return g.id, drop
		}
	}
	return "", nil
}

// zonesAt are the tiles of the group whose room x, y is in, for a tab dragged there.
func (m *Model) zonesAt(tab state.ID, x, y int) (group, []dropZone) {
	if m.aim == nil || !m.aim.left {
		return group{}, nil
	}
	for _, g := range m.layout().groups {
		if g.at.contains(x, y) {
			return g, dropZones(g.at, func(side dropSide) bool { return m.takesDrop(tab, g.id, side) })
		}
	}
	return group{}, nil
}

// takesDrop is movesTab for what is being dragged. An agent can always go into a group, if only to show its tab.
func (m *Model) takesDrop(tab, stack state.ID, side dropSide) bool {
	if m.aim.agent && (side == dropIn || tab == "") {
		return true
	}
	return m.movesTab(tab, stack, side)
}

// movesTab reports whether dropping a tab on a side of a group would change anything.
func (m *Model) movesTab(id, stack state.ID, side dropSide) bool {
	sp, t := m.tab(id)
	switch {
	case t == nil:
		return false
	case side == dropIn:
		return stack != t.Stack
	case m.narrow():
		return false
	case len(sp.StackTabs(t.Stack)) > 1:
		return true
	}
	// The only tab of its group would end up where it is, also next to the group that touches it on that side.
	return stack != t.Stack && !touches(sp, t.Stack, stack, dropDirections[side])
}

// touches reports whether stack a is all there is along side d of stack b.
func touches(sp *state.Space, a, b state.ID, d state.Direction) bool {
	rects := map[state.ID]state.Rect{}
	for _, st := range sp.Stacks() {
		rects[st.ID] = st.Rect
	}
	from, to := rects[a], rects[b]
	switch d {
	case state.Left:
		return from.X+from.W == to.X && from.Y == to.Y && from.H == to.H
	case state.Right:
		return to.X+to.W == from.X && from.Y == to.Y && from.H == to.H
	case state.Up:
		return from.Y+from.H == to.Y && from.X == to.X && from.W == to.W
	}
	return to.Y+to.H == from.Y && from.X == to.X && from.W == to.W
}

// dropPlace is where something dragged goes: before the tab of index in a group, or in a new one on a side of it.
type dropPlace struct {
	stack state.ID
	index int
	side  string // "" for in the group
}

// dropPlace is the place at x, y for the dragged tab, false if there is none.
func (m *Model) dropPlace(tab state.ID, x, y int) (dropPlace, bool) {
	if stack, drop := m.rowSlot(x, y); drop != nil {
		return dropPlace{stack: stack, index: drop.index}, true
	}
	g, zones := m.zonesAt(tab, x, y)
	z, ok := zoneAt(zones, x, y)
	if !ok {
		return dropPlace{}, false
	}
	return dropPlace{g.id, len(m.space().StackTabs(g.id)), directionNames[dropDirections[z.side]]}, true
}

// dropTab puts the dragged tab where it was let go, if that is a place for it.
func (m *Model) dropTab(id state.ID, x, y int) {
	m.dragTab(id, x, y)
	defer m.endTabDrag()
	if at, ok := m.dropPlace(id, x, y); ok {
		m.putTab(id, at)
	}
}

func (m *Model) putTab(id state.ID, at dropPlace) {
	switch _, t := m.tab(id); {
	case t == nil:
	case at.side != "":
		m.moveBeside(id, at.stack, at.side)
	case at.stack == t.Stack:
		m.moveTab(id, at.index)
	default:
		m.moveInto(id, at.stack, at.index)
	}
}

// moveInto puts a tab into another group, before the tab of index there, and shows it.
func (m *Model) moveInto(tab, stack state.ID, index int) {
	m.client.Act(api.MethodStackMoveTab, api.StackMoveTab{Tab: tab, Stack: stack, Index: index})
	m.client.Ordered(func() { m.selectTab(tab) })
}

// drawTabZones draws the tiles under a dragged tab and hides the cursor below them.
func (m *Model) drawTabZones(c *canvas, cursor *tea.Cursor) *tea.Cursor {
	if m.aim == nil {
		return cursor
	}
	if m.aim.view != "" {
		at := m.viewPlaces(m.aim.x, m.aim.y)
		if len(at.zones) == 0 {
			return cursor
		}
		c.drawDropZones(at.zones, at.hit, at.gives)
		return uncovered(cursor, at.room)
	}
	g, zones := m.zonesAt(m.aim.tab, m.aim.x, m.aim.y)
	if len(zones) == 0 {
		return cursor
	}
	var gives Rect
	hit, ok := zoneAt(zones, m.aim.x, m.aim.y)
	if ok {
		gives = dropRoom(g.at, hit.side)
	}
	c.drawDropZones(zones, hit, gives)
	return uncovered(cursor, g.at)
}

// drawTabDrop marks where the dragged tab would go.
func (m *Model) drawTabDrop(c *canvas) {
	if m.tabDrop != nil {
		c.SetCell(m.tabDrop.x, m.tabDrop.y, &uv.Cell{Content: "│", Width: 1, Style: look.Current().Focus})
	}
}
