package ui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestTabShowsTheIconOfAnAgentWhileItRuns(t *testing.T) {
	f := start(t, wide, 12, threeTabs)
	tab := f.model.space().Tabs[1]
	const agent, terminal = "⚇", "❯"
	is := func(when, want string) {
		t.Helper()
		for i, of := range f.model.space().Tabs {
			icon := terminal
			if of.ID == tab.ID {
				icon = want
			}
			if got := f.textOf("tab:" + string(of.ID)); !strings.HasPrefix(strings.TrimSpace(got), icon+" ") {
				t.Errorf("%s: tab %d shows %q, want %q", when, i, got, icon)
			}
		}
	}
	is("before", terminal)
	id := f.agent(tab, "claude", api.AgentWorking)
	is("with an agent", agent)

	// The name goes before the icon where there is little room.
	name := f.model.tabLabel(f.model.space(), tab)
	var row rowItems
	f.model.addTab(&row, f.model.layout().groups[0], tab, f.model.method.StringWidth(name)+tabExtra)
	if got := strings.TrimSpace(row.list[0].text); got != name {
		t.Errorf("with little room: %q, want %q", got, name)
	}

	f.server.SetAgents(tab.ID, "")
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Program: "bash"})
	f.settle()
	is("after its end", terminal)
}
