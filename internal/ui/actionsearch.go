package ui

import (
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What only the search of the list of actions finds, beside the actions.

var (
	searchedSections []settingsSection
	openSettingAt    func(m *Model, section, control int)
)

// Set up here because the sections lead back to the list of actions.
func init() { searchedSections, openSettingAt = settingsSections, (*Model).openSetting }

// tabCommands are the tabs of the other spaces. Those of the shown one are numbered actions.
func (m *Model) tabCommands() (out []command) {
	shown := m.space()
	for _, v := range m.views() {
		for _, sp := range v.c.Spaces() {
			if v.ID == m.machine.now.ID && shown != nil && sp.ID == shown.ID {
				continue
			}
			in := "In " + clean(sp.Name, false)
			if m.grouped() {
				in += " · " + machineName(v.Machine)
			}
			for _, t := range sp.Tabs {
				if t.Kind == state.KindMirror { // it is listed where it is
					continue
				}
				machine, key := v.ID, t.Key()
				out = append(out, command{id: "tab:" + string(scopedID(machine, key)), kind: "Tab",
					name: "Tab " + clean(m.tabName(v.c, sp, t), false), desc: in, icon: look.ActionIcon(kindTitle(t.Kind)),
					run: func(m *Model) { m.showTab(machine, key) }})
			}
		}
	}
	return out
}

// settingCommands are the settings, each opened at its place. A section that is no list of settings is one entry.
func (m *Model) settingCommands() (out []command) {
	if m.side.ConfigFile == "" {
		return nil
	}
	page := &settingsPage{file: config.ReadFile(m.side.ConfigFile)}
	add := func(section, control int, name, desc string) {
		out = append(out, command{id: "set:" + strconv.Itoa(section) + ":" + strconv.Itoa(control), kind: "Setting",
			name: name, desc: desc, icon: look.ActionIcon("Settings"),
			run: func(m *Model) { openSettingAt(m, section, control) }})
	}
	for i, section := range searchedSections {
		if section.load != nil {
			add(i, 0, section.name, "A section of the settings")
			continue
		}
		control := 0
		for _, it := range section.items(m, page) {
			if it.label != "" && len(it.controls) > 0 {
				desc := section.name
				if it.hint != "" {
					desc += " · " + it.hint
				}
				add(i, control, it.label, desc)
			}
			control += len(it.controls)
		}
	}
	return out
}

// openSetting opens the settings at a control of a section.
func (m *Model) openSetting(section, control int) {
	m.openSettingsAt(section)
	if p, ok := m.pop.(*settingsPage); ok {
		p.show(m, section)
		p.focus(m, control)
	}
}
