package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// moveMenu lists where a pane can go. A zoomed tab takes no pane.
func (m *Model) moveMenu(id state.ID, x, y int) {
	_, from := m.paneByID(id)
	if from == nil {
		return
	}
	var entries []entry
	for _, sp := range m.client.Spaces() {
		for _, t := range sp.Tabs {
			if t.ID == from.ID || t.Zoomed != "" {
				continue
			}
			tab := t.ID
			entries = append(entries, entry{label: clean(sp.Name+" · "+TabName(sp, t), false), run: func(m *Model) {
				m.sideMenu(id, tab, x, y)
			}})
		}
		entries = append(entries,
			entry{label: clean(sp.Name, false) + " · new tab", run: movePane(api.PaneMove{Pane: id, Space: sp.ID})})
	}
	entries = append(entries, entry{label: "New space", run: movePane(api.PaneMove{Pane: id, NewSpace: true})})
	m.openMenu(x, y, func(m *Model) bool { _, t := m.paneByID(id); return t == nil }, entries)
}

// sideMenu asks on which side of the focused pane of a tab the moved one goes.
func (m *Model) sideMenu(id, tab state.ID, x, y int) {
	var entries []entry
	for _, side := range []struct{ label, direction string }{
		{"Right", api.Right}, {"Down", api.Down}, {"Left", api.Left}, {"Up", api.Up},
	} {
		entries = append(entries,
			entry{label: side.label, run: movePane(api.PaneMove{Pane: id, Tab: tab, Direction: side.direction}), as: "Move"})
	}
	m.openMenu(x, y, func(m *Model) bool {
		_, from := m.paneByID(id)
		return from == nil || !slices.ContainsFunc(m.client.Spaces(), func(sp *state.Space) bool {
			return slices.ContainsFunc(sp.Tabs, func(t *state.Tab) bool { return t.ID == tab })
		})
	}, entries)
}

// movePane moves a pane and takes the view along.
func movePane(p api.PaneMove) func(*Model) {
	p.Focus = true
	return func(m *Model) {
		m.toTerminal()
		m.client.Act(api.MethodPaneMove, p)
	}
}
