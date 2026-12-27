// The questions follow herdr (src/client/shell/overlay_input.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// askName asks for a new name of an object, starting from the one it has.
func (m *Model) askName(title, name string, lost func(*Model) bool, take func(*Model, string)) {
	field := newRenaming(clean(name, false))
	input := &field
	m.show(&dialog{
		title: title, input: input, buttons: []string{"Save", "Cancel"}, lost: lost,
		accept: func(m *Model) { take(m, strings.TrimSpace(input.String())) },
	})
}

// renameSpace with an empty name goes back to the automatic one.
func (m *Model) renameSpace(id state.ID) {
	sp := m.spaceByID(id)
	if sp == nil {
		return
	}
	before := sp.Name
	m.askName("Rename space", before, func(m *Model) bool { return m.spaceByID(id) == nil },
		func(m *Model, name string) {
			if name != before {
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
	before := tab.Pane.Name
	m.askName("Rename pane", before, func(m *Model) bool { _, t := m.paneByID(id); return t == nil },
		func(m *Model, name string) {
			if name != before {
				m.client.Act(api.MethodPaneRename, api.Rename{ID: id, Name: name})
			}
		})
}

// askClose asks before closing id. space is the one that closes with it, "" if none does.
func (m *Model) askClose(title, detail, method string, id, space state.ID, lost func(*Model) bool) {
	lines, forgo := []string{detail}, func() {}
	if space != "" {
		lines, forgo = append(lines, m.keepNote(space)...), m.forgoes(space)
	}
	lines = append(lines, m.promptNote(id)...)
	m.show(&dialog{
		title: title, lines: lines, buttons: []string{"Close", "Cancel"}, lost: lost,
		accept: func(m *Model) {
			forgo()
			m.client.Act(method, api.Target{ID: id})
		},
	})
}

func (m *Model) askCloseSpace(id state.ID) {
	sp := m.spaceByID(id)
	switch {
	case sp == nil:
	case m.closesUnasked(id) && m.promptNote(id) == nil:
		m.client.Act(api.MethodSpaceClose, api.Target{ID: id})
	default:
		m.askClose("Close space?", `All programs in "`+clean(sp.Name, false)+`" will end.`,
			api.MethodSpaceClose, id, id, func(m *Model) bool { return m.spaceByID(id) == nil })
	}
}

// closesUnasked reports that confirm_close lets what takes space with it close without a question, "" for no
// space. It still asks while unsaved work would be lost or copying files would stop, and has drafts
// stored otherwise.
func (m *Model) closesUnasked(space state.ID) bool {
	if m.tabSettings().ConfirmClose != config.ConfirmNever {
		return false
	}
	if space == "" {
		return true
	}
	if m.unsaved(space) == WorkAtRisk || m.stopsWith(space) {
		return false
	}
	m.keepNote(space)
	return true
}

// lastDetail says why closing the last tab or pane of a space asks first.
func lastDetail(sp *state.Space, what string) string {
	return "This is the last " + what + ` of "` + clean(sp.Name, false) + `", so the space closes with it.`
}
