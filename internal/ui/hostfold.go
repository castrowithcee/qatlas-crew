// Collapsing a heading, and what shows of a collapsed machine,
// follow herdr (src/client/shell/endpoint_navigation.rs, endpoint_sidebar.rs,
// workspace_navigation.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// pinnedFoldKey is how the collapsed "Pinned" is remembered. No space and no
// machine has this key.
const pinnedFoldKey state.ID = "/pinned"

// hostFoldKey is how a collapsed machine is remembered among the collapsed spaces,
// whose keys never end like this.
func hostFoldKey(machine string) state.ID { return state.ID(machine) + "/" }

// foldKey is the key of the section of an entry: "Pinned" or its machine.
func (e sideEntry) foldKey() state.ID {
	if e.pin {
		return pinnedFoldKey
	}
	return hostFoldKey(e.view.ID)
}

// folded reports that the spaces of a section do not show in the list.
func (m *Model) folded(key state.ID) bool {
	return slices.Contains(m.side.Collapsed, key) && m.grouped()
}

// fold collapses a section, or shows it again.
func (m *Model) fold(key state.ID) {
	m.side.toggleGroups(key)
	m.side.save()
	m.relayout()
}

// sectionOf is the key of the section that holds a space or group.
func (m *Model) sectionOf(key state.ID) state.ID {
	for _, e := range m.spaceEntries() {
		if e.key() == key {
			return e.foldKey()
		}
	}
	machine, _ := splitKey(key)
	return hostFoldKey(machine)
}

// foldsMarked is fold for the section of the marked space. It reports whether
// the list has headings, and no key after the prefix stands in the way.
func (m *Model) foldsMarked() bool {
	if _, bound := m.keymap().Prefixed("space"); bound || !m.grouped() {
		return false
	}
	m.fold(m.sectionOf(m.markedEntry()))
	return true
}

// marks reports that an entry is the marked one, or the heading of the collapsed
// section that hides it.
func (m *Model) marks(e sideEntry, marked state.ID) bool {
	switch {
	case e.space != nil:
		return e.key() == marked
	case e.empty:
		return false
	}
	return m.folded(e.foldKey()) && m.sectionOf(marked) == e.foldKey()
}
