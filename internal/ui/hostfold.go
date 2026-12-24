// A click on the arrow of a heading, and what shows of a collapsed machine,
// follow herdr (src/client/shell/endpoint_navigation.rs, endpoint_sidebar.rs,
// workspace_navigation.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// actFold is the action of the arrow of a heading in the switcher.
const actFold = "fold"

// hostFoldKey is how a collapsed machine is remembered among the collapsed spaces,
// whose keys never end like this.
func hostFoldKey(machine string) state.ID { return state.ID(machine) + "/" }

// hostFolded reports that the spaces of a machine do not show in the list.
func (m *Model) hostFolded(machine string) bool {
	return slices.Contains(m.side.Collapsed, hostFoldKey(machine)) && m.grouped()
}

// foldHost collapses the spaces of a machine, or shows them again.
func (m *Model) foldHost(machine string) {
	m.side.toggleGroups(hostFoldKey(machine))
	m.side.save()
	m.relayout()
}

// foldsMarked is foldHost for the machine of the marked space. It reports whether
// the list has headings, and no key after the prefix stands in the way.
func (m *Model) foldsMarked() bool {
	if _, bound := m.keymap().Prefixed("space"); bound || !m.grouped() {
		return false
	}
	machine, _ := splitKey(m.markedEntry())
	m.foldHost(machine)
	return true
}

// marks reports that an entry is the marked one, or the heading of the collapsed
// machine that hides it.
func (m *Model) marks(e sideEntry, marked state.ID) bool {
	if e.space != nil {
		return e.key() == marked
	}
	machine, _ := splitKey(marked)
	return machine == e.view.ID && m.hostFolded(machine)
}

// hostStatus is the most urgent status of the agents of a machine.
func hostStatus(v *machineView) (status string) {
	for _, sp := range v.c.Spaces() {
		status = api.MoreUrgent(status, v.c.AgentStatus(sp.ID))
	}
	return status
}

// foldArea is where the arrow of a heading takes a click.
func foldArea(r Rect) Rect { return Rect{r.X, r.Y, min(3, r.Width), 1} }
