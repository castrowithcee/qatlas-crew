package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

const sectionSidebar = "Sidebar"

var sidebarSection int

// Set up here because the sections lead back to the menu that opens this one.
func init() {
	limitsSection = slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == largeName })
	sidebarSection = slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == sectionSidebar })
}

// listsMenu opens the menu of the tabs and headings of the two lists.
func (m *Model) listsMenu(x, y int) {
	show, as := "Show both lists", config.SidebarStacked
	if m.side.settings().Content == config.SidebarStacked {
		show, as = "Show as tabs", config.SidebarTabs
	}
	entries := []entry{{label: show, run: func(m *Model) { m.chooseSideContent(as) }}}
	if !m.away() {
		entries = append(entries, entry{label: "New space", run: func(m *Model) { m.do(actNewSpace) },
			key: m.boundKey(actNewSpace, 0)})
	}
	m.openMenu(x, y, nil, append(entries,
		entry{label: "Sidebar settings", run: func(m *Model) { m.openSettingsAt(sidebarSection) }}))
}

// chooseSideContent has the settings file remember how the lists show, and shows them so.
func (m *Model) chooseSideContent(as string) {
	if m.side.ConfigFile == "" {
		m.openSettings() // says that there is no file
		return
	}
	if err := config.ReadFile(m.side.ConfigFile).Set("sidebar_content", as); err != nil {
		m.hintRefused("The sidebar stays as it is: " + err.Error())
	} else if a := m.side.Alerts; a != nil && a.Reload != nil {
		a.Reload()
		m.restyle()
	}
	m.relayout()
}
