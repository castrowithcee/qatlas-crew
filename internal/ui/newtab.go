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

func (m *Model) newTab() {
	space, group := m.currentGroup()
	m.newTabIn(space, group, m.client.Stack())
}

// newTabIn creates a tab, asking for its name first unless that is switched off. Its number is filled in and
// selected, so that typing replaces it and enter takes it.
func (m *Model) newTabIn(space, group, stack state.ID) {
	if sp := m.spaceByID(space); sp != nil && len(sp.Stacks()) < 2 {
		stack = "" // the only one, which a server without stacks does not know
	}
	create := func(m *Model, name string) {
		m.closeFiles()
		m.client.Act(api.MethodTabCreate, api.TabCreate{Space: space, Group: group, Stack: stack, Name: name, Focus: true})
	}
	sp := m.spaceByID(space)
	if sp == nil || !m.tabSettings().AskName {
		create(m, "")
		return
	}
	number := strconv.Itoa(len(sp.Tabs) + 1)
	input := &renaming{Line: line.Selected(number)}
	m.show(&dialog{
		title: "New tab", input: input, buttons: []string{"Create", newAgentTitle, "Cancel"},
		lost: func(m *Model) bool { return m.spaceByID(space) == nil || stack != "" && !m.hasStack(stack) },
		picks: []func(*Model){func(m *Model) {
			name := strings.TrimSpace(input.String())
			if name == number {
				name = "" // the tab stays unnamed and follows its place
			}
			create(m, name)
		}, func(m *Model) { m.newAgentIn(agentPlace{space, group, stack}) }, nil},
	})
}
