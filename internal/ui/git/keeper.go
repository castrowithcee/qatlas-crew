package git

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// Unsaved implements ui.Keeper: a typed commit message is kept nowhere but here.
func (a *Area) Unsaved() ui.Work {
	for _, m := range a.at.messages {
		if m.written() {
			return ui.WorkAtRisk
		}
	}
	return ui.WorkNone
}

// Store implements ui.Keeper. There is nowhere to keep a message.
func (a *Area) Store() tea.Cmd { return nil }
