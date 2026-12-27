package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// moveMenu lists where a pane can go: into a tab of its own.
func (m *Model) moveMenu(id state.ID, x, y int) {
	var entries []entry
	for _, sp := range m.client.Spaces() {
		entries = append(entries,
			entry{label: clean(sp.Name, false) + " · new tab", run: movePane(api.PaneMove{Pane: id, Space: sp.ID})})
	}
	entries = append(entries, entry{label: "New space", run: movePane(api.PaneMove{Pane: id, NewSpace: true})})
	m.openMenu(x, y, func(m *Model) bool { _, t := m.paneByID(id); return t == nil }, entries)
}

// movePane moves a pane and takes the view along.
func movePane(p api.PaneMove) func(*Model) {
	p.Focus = true
	return func(m *Model) {
		m.toTerminal()
		m.client.Act(api.MethodPaneMove, p)
	}
}
