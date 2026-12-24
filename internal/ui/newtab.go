package ui

import (
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

func (m *Model) tabSettings() config.Tabs {
	if m.side.Tabs == nil {
		return config.DefaultTabs()
	}
	return m.side.Tabs()
}

func (m *Model) newTab() { m.newTabIn(m.currentGroup()) }

// newTabIn creates a tab, asking for its name first unless that is switched off. Its number is filled in and
// selected, so that typing replaces it and enter takes it.
func (m *Model) newTabIn(space, group state.ID) {
	create := func(m *Model, name string) {
		m.client.Act(api.MethodTabCreate, api.TabCreate{Space: space, Group: group, Name: name, Focus: true})
	}
	sp := m.spaceByID(space)
	if sp == nil || !m.tabSettings().AskName {
		create(m, "")
		return
	}
	number := strconv.Itoa(len(sp.Tabs) + 1)
	input := &renaming{Line: line.Selected(number)}
	m.show(&dialog{
		title: "New tab", input: input, buttons: []string{"Create", "Cancel"},
		lost: func(m *Model) bool { return m.spaceByID(space) == nil },
		accept: func(m *Model) {
			name := strings.TrimSpace(input.String())
			if name == number {
				name = "" // the tab stays unnamed and follows its place
			}
			create(m, name)
		},
	})
}
