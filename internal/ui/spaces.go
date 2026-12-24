package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// pickSpace opens a menu of the spaces and their groups, on the shown one.
func (m *Model) pickSpace() {
	m.leaveMode()
	m.showList(false)
	var entries []entry
	at := 0
	for i, e := range m.spaceEntries() {
		name := e.space.Name
		if e.group != nil {
			name = "  " + e.group.Name
		}
		id := e.id()
		if id == m.currentEntry() {
			at = i
		}
		entries = append(entries, entry{clean(name, false), func(m *Model) { m.openEntry(id) }})
	}
	m.openMenu(0, 0, nil, entries)
	if c, ok := m.pop.(*contextMenu); ok {
		c.menu.At = at
		m.relayout()
	}
}

func stepSpace(by int) func(*Model) {
	return func(m *Model) {
		m.showList(false)
		spaces := m.client.Spaces()
		current, _ := m.client.Tab()
		i := slices.IndexFunc(spaces, func(s *state.Space) bool { return s.ID == current.ID })
		m.openEntry(spaces[(i+by+len(spaces))%len(spaces)].ID)
	}
}

func (m *Model) switchSpace(n int) {
	m.showList(false)
	if spaces := m.client.Spaces(); n >= 1 && n <= len(spaces) {
		m.openEntry(spaces[n-1].ID)
	}
}

func (m *Model) showAgent(e agentEntry) {
	m.areas.focused, m.dirty = false, true
	m.focusPane(e.info.ID)
}

func stepAgent(by int) func(*Model) {
	return func(m *Model) {
		m.showList(true)
		agents := m.agentEntries()
		n := len(agents)
		if n == 0 {
			return
		}
		i := slices.IndexFunc(agents, func(e agentEntry) bool { return e.info.ID == m.client.Focused() })
		if i < 0 {
			i = 0
			if by > 0 {
				i = -1
			}
		}
		m.showAgent(agents[(i+by+n)%n])
	}
}

func (m *Model) switchAgent(n int) {
	m.showList(true)
	if agents := m.agentEntries(); n >= 1 && n <= len(agents) {
		m.showAgent(agents[n-1])
	}
}
