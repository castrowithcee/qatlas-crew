package git

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// Unsaved implements ui.Keeper: a typed commit message is kept nowhere but here.
func (a *Area) Unsaved(space state.ID) ui.Work {
	for _, p := range a.places {
		if space != "" && p.space != space || !slices.ContainsFunc(a.client.Spaces(), func(s *state.Space) bool { return s.ID == p.space }) {
			continue
		}
		for _, m := range p.messages {
			if m.written() {
				return ui.WorkAtRisk
			}
		}
	}
	return ui.WorkNone
}

// Store implements ui.Keeper. There is nowhere to keep a message.
func (a *Area) Store() tea.Cmd { return nil }
