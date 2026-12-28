package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The client keeps the pinned spaces of other machines, so that they stand below
// "Pinned" also while a machine has not been reached since the start. What a
// machine tells replaces what was kept of it.

// rememberedName is the most characters of a name from the file that show.
const rememberedName = 100

// rememberedSpace is a pinned space of another machine as last told.
type rememberedSpace struct {
	Machine string   `json:"machine"`
	ID      state.ID `json:"id"`
	Name    string   `json:"name"`
}

// unreached reports that nothing is known of a machine since the start.
func (m *Model) unreached(v *machineView) bool { return m.grouped() && v.Client == nil }

// pinnedOf are the pinned spaces of a machine, of an unreached one those kept.
func (m *Model) pinnedOf(v *machineView) (out []*state.Space) {
	if !m.unreached(v) {
		for _, sp := range v.c.Spaces() {
			if sp.Pinned {
				out = append(out, sp)
			}
		}
		return out
	}
	for _, r := range m.side.Remembered {
		if r.Machine == v.ID && v.ID != machines.Own {
			name := []rune(clean(r.Name, false))
			out = append(out, &state.Space{ID: r.ID, Name: string(name[:min(len(name), rememberedName)]), Pinned: true})
		}
	}
	return out
}

// notePinned takes in what the other machines have pinned. Those removed or
// switched off are forgotten.
func (m *Model) notePinned() {
	if m.machine.all == nil {
		return
	}
	views := m.views()
	var now []rememberedSpace
	for _, r := range m.side.Remembered {
		i := slices.IndexFunc(views, func(v *machineView) bool { return v.ID == r.Machine })
		// A list of machines that cannot be read says nothing about them.
		if i >= 0 && views[i].Client == nil || i < 0 && m.machine.all.Trouble() != nil {
			now = append(now, r)
		}
	}
	for _, v := range views {
		if v.ID == machines.Own || v.Client == nil {
			continue
		}
		for _, sp := range v.c.Spaces() {
			if sp.Pinned {
				now = append(now, rememberedSpace{v.ID, sp.ID, sp.Name})
			}
		}
	}
	if !slices.Equal(now, m.side.Remembered) {
		m.side.Remembered = now
		m.side.save()
	}
}
