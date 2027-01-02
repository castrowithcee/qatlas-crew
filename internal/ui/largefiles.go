package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// LargeShower is an area that can show what is over its limits in a repository.
type LargeShower interface {
	Area
	// ShowLarge takes a repository as git.repos names it, "" for that of the folder.
	ShowLarge(repo string)
}

const largeName = "Large files"

// openLargeFiles opens the overview with the large files of repo, and offers the update where the server cannot list
// them.
func (m *Model) openLargeFiles(repo string) {
	m.openView(state.KindOverview, func(a Area) {
		if s, ok := a.(LargeShower); ok {
			s.ShowLarge(repo)
		}
	})
	if !m.client.Can(proto.CapLargeFiles) {
		m.tellOutdated(m.machine.now.ID, "Listing large files")
	}
}

func (m *Model) largeCommands() []command {
	if !slices.Contains(m.offered(), state.KindOverview) {
		return nil
	}
	return []command{{id: "open:large", name: largeName, desc: "Files and functions over their limits in this project",
		icon: look.ActionIcon(largeName), run: func(m *Model) { m.openLargeFiles("") }}}
}
