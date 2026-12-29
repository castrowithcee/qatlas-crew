package ui

import (
	"cmp"
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// withTerminal names the way back from full width.
const withTerminal = "With terminal"

// large reports that a view shows in full width. It ends with the keyboard of the view, so that every tab the user goes
// to comes into sight.
func (m *Model) large() bool { return m.dock.large && m.viewWithKeys() != "" }

// fitsBoth reports that there is room for the groups and the second sidebar beside each other. Without it a view covers
// the groups anyway.
func (m *Model) fitsBoth() bool {
	return !m.narrow() && m.side.Dock.size(m.mainRoom()) > 0
}

// opensLarge reports that a view that is not open was last closed in full width in this space.
func (m *Model) opensLarge(kind state.Kind) bool {
	sp := m.space()
	return sp != nil && !m.side.Dock.holds(kind) && slices.Contains(m.side.Dock.Large[m.foldID(sp.ID)], kind)
}

// toggleFullWidth shows the view with the keyboard over the whole space or beside the groups again. From a terminal it
// takes the view that is open.
func (m *Model) toggleFullWidth() {
	k := m.viewWithKeys()
	switch {
	case m.narrow():
		m.hintRefused("This window shows one thing at a time")
		return
	case k != "" && !m.fitsBoth():
		m.leaveView()
		return
	case k == "" && len(m.side.Dock.Columns) == 0:
		m.hintRefused("Open Overview, Files or Git first")
		return
	case k == "":
		m.openArea(m.side.Dock.lead())
	}
	m.dock.large, m.dock.beside = !m.dock.large, true
	m.relayout()
}

// spaceRow is the row over a view that covers the groups: the tabs of all of them.
func (m *Model) spaceRow(l *layout) group {
	_, tab := m.client.Tab()
	row := l.main
	row.Height = min(row.Height, 1)
	corner := group{id: tab.Stack, tab: tab, first: true, last: true, tools: row.Width}
	if i := slices.IndexFunc(l.groups, func(g group) bool { return g.last }); i >= 0 {
		corner = l.groups[i]
		if corner.corner != nil {
			corner = *corner.corner
		}
	}
	return group{tab: tab, row: row, first: true, last: true, tabs: row.Width, tools: row.Width, corner: &corner}
}

// sizeButton changes the size of a view. The way back has its name, for it is what leads to the terminals.
func (m *Model) sizeButton(kind state.Kind) barItem {
	text, tip := cmp.Or(m.iconStyles().Icon(look.IconLarge), "□"), m.actionTip(actFullWidth)
	if m.large() {
		text = look.Labeled(m.iconStyles(), withTerminal)
		tip = Tip("", "Show the terminals again, with this view beside them", m.boundKey(actFullWidth, 0), 0)
	}
	it := m.barButton("viewsize:"+string(kind), text, target{kind: onViewSize, action: string(kind), tip: tip})
	it.icon = true
	return it
}

// dropSizes forgets the sizes of views in spaces that are gone. A machine that is not reached, or whose session is still
// empty, says nothing about its spaces.
func (m *Model) dropSizes() {
	before := len(m.side.Dock.Large)
	maps.DeleteFunc(m.side.Dock.Large, func(key state.ID, _ []state.Kind) bool {
		machine, id := splitKey(key)
		v, ok := m.viewOf(machine)
		if !ok {
			return m.machine.all != nil && m.machine.all.Trouble() == nil
		}
		spaces := v.c.Spaces()
		return len(spaces) > 0 && !slices.ContainsFunc(spaces, func(sp *state.Space) bool { return sp.ID == id })
	})
	if len(m.side.Dock.Large) != before {
		m.side.save()
	}
}

func growsView(m *Model, s commandScope) bool   { return s.view != "" && m.fitsBoth() && !m.large() }
func shrinksView(m *Model, s commandScope) bool { return s.view != "" && m.fitsBoth() && m.large() }
