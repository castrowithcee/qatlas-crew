package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
)

// pickSpace opens a menu of the spaces and their groups, on the shown one.
func (m *Model) pickSpace() {
	m.leaveMode()
	m.showList(false)
	var entries []entry
	at := 0
	current := m.foldID(m.currentEntry())
	for i, e := range m.spaceEntries() {
		name := clean(e.space.Name, false)
		if e.group != nil {
			name = "  " + clean(e.group.Name, false)
		}
		if m.grouped() && e.view.ID != m.machine.now.ID {
			name += " · " + machineName(e.view.Machine)
		}
		if e.key() == current {
			at = i
		}
		machine, id := e.view.ID, e.id()
		entries = append(entries, entry{label: name, run: func(m *Model) { m.openSpace(machine, id) }})
	}
	m.openMenu(0, 0, nil, entries)
	if c, ok := m.pop.(*contextMenu); ok {
		c.menu.At = at
		m.relayout()
	}
}

// stepSpace goes by places in the lists, over the machines that are connected.
func stepSpace(by int) func(*Model) {
	return func(m *Model) {
		m.showList(false)
		sp, _ := m.client.Tab()
		now := m.machine.now.ID
		spaces := slices.DeleteFunc(m.allSpaces(), func(s spaceRef) bool {
			return m.unreached(s.view) || s.view.ID != now && s.view.State != machines.Connected
		})
		if len(spaces) == 0 {
			return
		}
		i := slices.IndexFunc(spaces, func(s spaceRef) bool { return s.view.ID == now && s.id == sp.ID })
		to := spaces[(i+by+len(spaces))%len(spaces)]
		m.openSpace(to.view.ID, to.id)
	}
}

func (m *Model) switchSpace(n int) {
	m.showList(false)
	if spaces := m.allSpaces(); n >= 1 && n <= len(spaces) {
		m.openSpace(spaces[n-1].view.ID, spaces[n-1].id)
	}
}

func (m *Model) showAgent(e agentEntry) {
	m.openAgent(e.view.ID, e.info.ID)
}

func stepAgent(by int) func(*Model) {
	return func(m *Model) {
		m.showList(true)
		agents := m.agentEntries()
		n := len(agents)
		if n == 0 {
			return
		}
		focused := m.foldID(m.client.Focused())
		i := slices.IndexFunc(agents, func(e agentEntry) bool { return e.key() == focused })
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
