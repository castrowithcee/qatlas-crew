// The questions follow herdr (src/client/shell/overlay_input.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// askName asks for a new name of an object, starting from the one it has.
func (m *Model) askName(title, name string, lost func(*Model) bool, take func(*Model, string)) {
	text := []rune(clean(name, false))
	input := &renaming{text: text, pos: len(text)}
	m.show(&dialog{
		title: title, input: input, buttons: []string{"Save", "Cancel"}, lost: lost,
		accept: func(m *Model) { take(m, strings.TrimSpace(string(input.text))) },
	})
}

// renameSpace changes nothing for an empty name, as with a tab.
func (m *Model) renameSpace(id state.ID) {
	sp := m.spaceByID(id)
	if sp == nil {
		return
	}
	before := sp.Name
	m.askName("Rename space", before, func(m *Model) bool { return m.spaceByID(id) == nil },
		func(m *Model, name string) {
			if name != "" && name != before {
				m.client.Act(api.MethodSpaceRename, api.Rename{ID: id, Name: name})
			}
		})
}

// renamePane takes the name of a pane away if it is left empty.
func (m *Model) renamePane(id state.ID) {
	_, tab := m.paneByID(id)
	if tab == nil {
		return
	}
	before := tab.Pane(id).Name
	m.askName("Rename pane", before, func(m *Model) bool { _, t := m.paneByID(id); return t == nil },
		func(m *Model, name string) {
			if name != before {
				m.client.Act(api.MethodPaneRename, api.Rename{ID: id, Name: name})
			}
		})
}

// askClose asks before closing id. space is the one that closes with it, "" if none does.
func (m *Model) askClose(title, detail, method string, id, space state.ID, lost func(*Model) bool) {
	lines := []string{detail}
	if space != "" {
		lines = append(lines, m.keepNote(space)...)
	}
	m.show(&dialog{
		title: title, lines: lines, buttons: []string{"Close", "Cancel"}, lost: lost,
		accept: func(m *Model) { m.client.Act(method, api.Target{ID: id}) },
	})
}

func (m *Model) askCloseSpace(id state.ID) {
	if sp := m.spaceByID(id); sp != nil {
		m.askClose("Close space?", `All programs in "`+clean(sp.Name, false)+`" will end.`,
			api.MethodSpaceClose, id, id, func(m *Model) bool { return m.spaceByID(id) == nil })
	}
}

// lastDetail says why closing the last tab or pane of a space asks first.
func lastDetail(sp *state.Space, what string) string {
	return "This is the last " + what + ` of "` + clean(sp.Name, false) + `", so the space closes with it.`
}

// closeTabID asks first if the space would close with the tab.
func (m *Model) closeTabID(id state.ID) {
	sp, tab := m.tab(id)
	switch {
	case tab == nil:
	case len(sp.Tabs) == 1:
		m.askClose("Close tab?", lastDetail(sp, "tab"), api.MethodTabClose, id, sp.ID,
			func(m *Model) bool { _, t := m.tab(id); return t == nil })
	default:
		m.client.Act(api.MethodTabClose, api.Target{ID: id})
	}
}

// closePaneID asks first if the space would close with the pane.
func (m *Model) closePaneID(id state.ID) {
	sp, tab := m.paneByID(id)
	switch {
	case tab == nil:
	case len(sp.Tabs) == 1 && len(tab.PaneIDs()) == 1:
		m.askClose("Close pane?", lastDetail(sp, "pane"), api.MethodPaneClose, id, sp.ID,
			func(m *Model) bool { _, t := m.paneByID(id); return t == nil })
	default:
		m.client.Act(api.MethodPaneClose, api.Target{ID: id})
	}
}
