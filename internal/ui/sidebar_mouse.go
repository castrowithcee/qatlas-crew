// The gestures follow herdr (src/client/shell/mouse.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func (m *Model) placeSide(r Rect, add func(Surface, target)) {
	p := m.side.parts(r)
	put := func(id string, r Rect, kind targetKind) {
		if r.Width > 0 && r.Height > 0 {
			add(Surface{ID: id, Rect: r}, target{kind: kind})
		}
	}
	put("spaces", p.spaces, onSpaces)
	entries, list := m.spaceList(p)
	list.each(func(i int, r Rect) {
		e := entries[i]
		if e.space == nil {
			add(Surface{ID: "host:" + e.view.ID, Rect: r}, target{kind: onHost, machine: e.view.ID})
			if !p.strip {
				add(Surface{ID: "fold:" + e.view.ID, Rect: foldArea(r)}, target{kind: onHostFold, machine: e.view.ID})
			}
			return
		}
		at := target{kind: onSpace, id: e.id(), machine: e.view.ID}
		add(Surface{ID: "space:" + string(e.key()), Rect: r}, at)
		if e.group == nil && len(e.space.Groups) > 0 && !p.strip {
			at.kind = onGroups
			add(Surface{ID: "groups:" + string(e.key()), Rect: Rect{r.X + r.Width - 1, r.Y, 1, 1}}, at)
		}
	})
	if _, at := list.bar(); list.scrolls() {
		put("spacebar", at, onSpaceBar)
	}
	put("agents", p.agents, onAgents)
	agents, list := m.agentList(p)
	list.each(func(i int, r Rect) {
		e := agents[i]
		add(Surface{ID: "agent:" + string(e.key()), Rect: r}, target{kind: onAgent, id: e.info.ID, machine: e.view.ID})
	})
	if _, at := list.bar(); list.scrolls() {
		put("agentbar", at, onAgentBar)
	}
	put("newspace", p.add, onNewSpace)
	put("menu", p.menu, onMenu)
	spacesTab, agentsTab := m.sideTabs(p)
	put("spacestab", spacesTab, onSpacesTab)
	put("agentstab", agentsTab, onAgentsTab)
	put("spaceshead", p.spacesHead, onListHead)
	put("agentshead", p.agentsHead, onListHead)
	put("sort", m.sortButton(p), onSort)
	if p.splits {
		put("split", p.split, onSplit)
	}
	if !p.strip {
		put("edge", p.edge, onEdge)
	}
	put("sidetoggle", p.toggle, onSideToggle)
}

// sideGesture handles everything in the sidebar.
func (m *Model) sideGesture(t target, g Gesture) {
	if g.Kind == WheelStep {
		m.wheelSide(t.kind, g)
		return
	}
	switch t.kind {
	case onEdge:
		m.dragEdge(g)
	case onSplit:
		m.dragSplit(g)
	case onSpaceBar, onAgentBar:
		m.dragSideBar(t.kind, g)
	case onSpace:
		m.spaceGesture(t, g)
	case onHost:
		if clicked(g) {
			m.client.Ordered(func() { m.openHost(t.machine) })
		}
	default:
		if clicked(g) {
			m.client.Ordered(func() { m.sideClick(t) })
		}
	}
}

func (m *Model) sideClick(t target) {
	switch t.kind {
	case onSideToggle:
		m.toggleSide()
	case onNewSpace:
		m.do(actNewSpace)
	case onSort:
		m.side.Urgent, m.side.firstAgent = !m.side.Urgent, 0
		m.side.save()
		m.relayout()
	case onSpacesTab, onAgentsTab:
		m.showList(t.kind == onAgentsTab)
	case onHostFold:
		m.foldHost(t.machine)
	case onGroups:
		m.side.toggleGroups(scopedID(t.machine, t.id))
		m.side.save()
		m.relayout()
	case onAgent:
		m.toTerminal()
		m.openAgent(t.machine, t.id)
	}
}

// showList shows the tab of the spaces or of the agents.
func (m *Model) showList(agents bool) {
	if m.side.Agents != agents {
		m.side.Agents = agents
		m.side.save()
		m.relayout()
	}
}

// wheelSide scrolls the list under the pointer by one entry.
func (m *Model) wheelSide(kind targetKind, g Gesture) {
	if g.Sideways {
		return
	}
	switch kind {
	case onSpaces, onHost, onHostFold, onSpace, onGroups, onSpaceBar:
		m.scrollSide(onSpaceBar, func(l sideList) int { return l.first + g.Steps })
	case onAgents, onAgent, onAgentBar:
		m.scrollSide(onAgentBar, func(l sideList) int { return l.first + g.Steps })
	}
}

func (m *Model) dragSideBar(kind targetKind, g Gesture) {
	m.scrollSide(kind, func(l sideList) int {
		bar, at := l.bar()
		if offset, ok := bar.drag(g, at.Y, &m.drag.grab); ok {
			return l.last() - offset
		}
		return l.first
	})
}

func (m *Model) scrollSide(kind targetKind, to func(sideList) int) {
	p := m.side.parts(m.layout().side)
	if kind == onSpaceBar {
		_, l := m.spaceList(p)
		m.side.firstSpace = min(max(to(l), 0), l.last())
	} else {
		_, l := m.agentList(p)
		m.side.firstAgent = min(max(to(l), 0), l.last())
	}
	m.relayout()
}

func moves(g Gesture) bool {
	return g.Button == Left && (g.Kind == DragStart || g.Kind == DragMove || g.Kind == DragEnd)
}

func (m *Model) dragEdge(g Gesture) {
	switch {
	case g.Kind == DoubleClick:
		m.side.Width = 0
	case moves(g):
		set := m.side.settings()
		m.side.Width = min(max(g.X+1, set.MinWidth), set.MaxWidth)
	default:
		return
	}
	m.endSideDrag(g)
}

func (m *Model) dragSplit(g Gesture) {
	r := m.layout().side
	switch {
	case g.Kind == DoubleClick:
		m.side.Split = 0
	case moves(g):
		m.side.Split = min(max(float64(g.Y-r.Y)/float64(max(r.Height, 1)), splitLeast), splitMost)
	default:
		return
	}
	m.endSideDrag(g)
}

func (m *Model) endSideDrag(g Gesture) {
	if g.Kind == DragEnd || g.Kind == DoubleClick {
		m.side.save()
	}
	m.relayout()
}

func (m *Model) toggleSide() {
	if m.full || m.width <= max(narrowWidth, m.side.narrowLimit()) {
		return // in full screen or too narrow a terminal nothing would show
	}
	m.side.Hidden = !m.side.Hidden
	folded := m.side.Hidden
	m.side.Folded = &folded
	m.side.save()
	m.relayout()
}

// spaceGesture opens a space or moves it among those of its machine.
func (m *Model) spaceGesture(t target, g Gesture) {
	v, ok := m.viewOf(t.machine)
	if !ok {
		return
	}
	movable := !m.flat() && v.State == machines.Connected &&
		slices.ContainsFunc(v.c.Spaces(), func(sp *state.Space) bool { return sp.ID == t.id })
	switch {
	case clicked(g):
		m.client.Ordered(func() { m.openSpace(t.machine, t.id) })
	case g.Kind == DragCancel:
		m.side.dragged, m.side.slot, m.dirty = "", nil, true
	case !movable || !moves(g):
	case g.Kind == DragEnd:
		slot := m.slotAt(t.machine, t.id, g.Y)
		m.side.dragged, m.side.slot, m.dirty = "", nil, true
		if slot != nil {
			moveSpace(v.c, t.id, slot.before)
		}
	default:
		m.side.dragged, m.side.slot, m.dirty = scopedID(t.machine, t.id), m.slotAt(t.machine, t.id, g.Y), true
	}
}

// block is the range of rows that holds the spaces of a machine.
func block(rows []sideEntry, machine string) (lo, hi int) {
	lo = -1
	for i, e := range rows {
		if e.space != nil && e.view.ID == machine {
			if lo < 0 {
				lo = i
			}
			hi = i + 1
		}
	}
	return max(lo, 0), hi
}

// slotAt returns the gap closest to a row where a dragged space can go, nil
// outside the list and, with several machines, outside those of its own.
func (m *Model) slotAt(machine string, id state.ID, y int) *dropSlot {
	p := m.side.parts(m.layout().side)
	entries, list := m.spaceList(p)
	lo, hi := block(entries, machine)
	below := p.spaces.Y + p.spaces.Height
	if y < p.spaces.Y-1 || y >= below || hi == 0 {
		return nil
	}
	slots, top, bottom := dropSlots(id, entries, list, lo, hi, below)
	if m.grouped() && (y < top-1 || y > bottom) {
		return nil
	}
	var best *dropSlot
	for i, s := range slots {
		if best == nil || abs(y-s.row) < abs(y-best.row) {
			best = &slots[i]
		}
	}
	return best
}

// dropSlots returns the gaps in the rows lo to hi that show, and the rows these
// take.
func dropSlots(id state.ID, entries []sideEntry, list sideList, lo, hi, most int) (slots []dropSlot, top, bottom int) {
	fits := dropsBefore(id, entries[lo:hi])
	top = -1
	list.each(func(i int, r Rect) {
		if i < lo || i >= hi {
			return
		}
		if top < 0 {
			top = r.Y
		}
		if fits(i - lo) {
			slots = append(slots, dropSlot{entries[i].space.ID, r.Y - 1})
		}
		bottom = r.Y + r.Height
	})
	switch next := list.end(); {
	case bottom >= most || next < lo:
	case next >= hi:
		if fits(hi - lo) {
			slots = append(slots, dropSlot{"", bottom})
		}
	case fits(next - lo):
		slots = append(slots, dropSlot{entries[next].space.ID, bottom})
	}
	return slots, top, bottom
}

// moveSpace puts a space before another one, or at the end.
func moveSpace(c *client.Client, id, before state.ID) {
	var order []state.ID
	from := 0
	for i, sp := range c.Spaces() {
		if sp.ID == id {
			from = i
		} else {
			order = append(order, sp.ID)
		}
	}
	to := slices.Index(order, before)
	if to < 0 {
		to = len(order)
	}
	if id != before && to != from {
		c.Act(api.MethodSpaceMove, api.SpaceMove{ID: id, Index: to})
	}
}

// openEntry shows a space or one of its groups on the tab looked at there
// last. An area that hides the panes stays, for it shows spaces too.
func (m *Model) openEntry(id state.ID) {
	m.areas.focused, m.dirty = false, true
	entries := m.spaceEntries()
	i := slices.IndexFunc(entries, func(e sideEntry) bool { return e.view.ID == m.machine.now.ID && e.id() == id })
	if i < 0 || id == m.currentEntry() {
		return
	}
	e := entries[i]
	var tab state.ID
	if len(e.space.Groups) > 0 && !m.flat() {
		for _, t := range e.space.Tabs {
			if t.Group == e.groupID() && (tab == "" || t.ID == m.side.tabs[id]) {
				tab = t.ID
			}
		}
	}
	if tab == "" && e.group != nil {
		m.client.Act(api.MethodTabCreate, api.TabCreate{Space: e.space.ID, Group: e.group.ID, Focus: true})
		return
	}
	if tab == "" {
		m.client.Act(api.MethodSpaceSelect, api.Target{ID: e.space.ID})
		return
	}
	m.client.Act(api.MethodTabSelect, api.Target{ID: tab})
}
