package ui

import (
	"cmp"
	"errors"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	newAgentTitle = "New agent"
	newAgentWidth = 60
	newAgentHigh  = 20
)

// agentPlace is where a new agent goes. Without a group it starts in the folder of the space.
type agentPlace struct {
	space, group state.ID
	stack        state.ID // "" for the active one
}

func (m *Model) newAgent() {
	space, group := m.currentGroup()
	m.newAgentIn(agentPlace{space, group, m.client.Stack()})
}

// newAgentIn lets the user choose one of the agents of the machine of the space, and starts it there.
func (m *Model) newAgentIn(at agentPlace) {
	sp := m.spaceByID(at.space)
	if sp == nil {
		return
	}
	if len(sp.Stacks()) < 2 {
		at.stack = "" // the only one, which a server without stacks does not know
	}
	var found []api.Integration
	said := "Looking for agents..."
	list := &searchList{
		title: newAgentTitle, hint: "Search agents", width: newAgentWidth, height: newAgentHigh,
		rows: func(_ *Model, words []string, _, _ int) []listRow {
			if said != "" {
				return []listRow{{spans: []span{{" " + said, look.Current().Quiet}}}}
			}
			var out []listRow
			for _, a := range found {
				if name := clean(a.Name, false); holdsAll(name+" "+a.ID, words) {
					out = append(out, listRow{id: a.ID, spans: []span{{text: " " + name}}})
				}
			}
			return out
		},
		buttons: []listButton{{key: "enter", main: true, run: func(m *Model, s *searchList, id string) {
			i := slices.IndexFunc(found, func(a api.Integration) bool { return a.ID == id })
			if i < 0 {
				return
			}
			m.closePopup()
			m.startAgent(at, found[i], s.only == 1)
		}}},
	}
	if !m.narrow() {
		list.caption, list.filters = "Open in", []string{"new tab", "new group beside"}
		list.buttons = append(list.buttons, listButton{key: "tab",
			run: func(m *Model, s *searchList, _ string) { s.filter(m, s.only+1) }})
	}
	m.show(list)
	request(m, api.MethodIntegrationList, nil, func(res api.Integrations, err error) {
		found = m.startable(res.Integrations)
		switch {
		case err != nil:
			said = "The agents cannot be read: " + clean(why(err), false)
		case len(found) == 0:
			said = "No agent was found on this machine."
		default:
			said = ""
		}
		m.relayout()
	})
}

// startable are the agents that are there, the one started last first.
func (m *Model) startable(all []api.Integration) []api.Integration {
	out := slices.DeleteFunc(slices.Clone(all), func(a api.Integration) bool { return a.State == api.IntegrationNotFound })
	if i := slices.IndexFunc(out, func(a api.Integration) bool { return a.ID == m.side.LastAgent }); i > 0 {
		last := out[i]
		out = slices.Insert(slices.Delete(out, i, i+1), 0, last)
	}
	return out
}

// startAgent opens a terminal in the folder of the place and starts the agent in its shell, which stays when it ends.
func (m *Model) startAgent(at agentPlace, a api.Integration, beside bool) {
	m.closeFiles()
	m.side.LastAgent = a.ID
	m.side.save()
	// All of it is for this machine, also if the user looks at another one by then.
	c := m.client.Client
	of := api.PathAt{FilesAt: api.FilesAt{Space: cmp.Or(at.group, at.space)}}
	c.Call(api.MethodPathOf, of, decoded(func(dir api.FullPath, err error) {
		if err != nil && at.group == "" && !refusedWith(err, api.CodeUnknownMethod) { // a group knows its folder itself
			m.agentFailed(a, err)
			return
		}
		tab := api.TabCreate{Space: at.space, Group: at.group, Stack: at.stack, Focus: true, Launch: api.Launch{Dir: dir.Path}}
		c.ActFor(api.MethodTabCreate, tab, decoded(func(got api.Created, err error) {
			if err != nil {
				m.agentFailed(a, err)
				return
			}
			c.Ordered(func() {
				if beside {
					putBeside(c, got.Tab)
				}
				m.launchAgent(c, a, got.Pane)
			})
		}))
	}))
}

// putBeside moves a tab out of its stack into one of its own on the right. Unlike a split it keeps its worktree group.
func putBeside(c *client.Client, id state.ID) {
	if _, t := tabIn(c, id); t != nil {
		c.Act(api.MethodStackSplitTab, api.StackSplitTab{Tab: id, Stack: t.Stack, Direction: api.Right})
		c.Act(api.MethodTabSelect, api.Target{ID: id})
	}
}

func (m *Model) launchAgent(c *client.Client, a api.Integration, pane state.ID) {
	start := api.AgentStart{Name: freeAgentName(c, a.ID), Kind: a.ID, Pane: pane}
	c.Call(api.MethodAgentStart, start, decoded(func(_ api.AgentInfo, err error) {
		if err != nil && !agentRuns(c, pane, err) {
			m.agentFailed(a, err)
		}
	}))
}

func refusedWith(err error, code string) bool {
	var refused *proto.Error
	return errors.As(err, &refused) && refused.Code == code
}

// agentRuns reports that the agent has started although the server did not see it get ready: it asks something first,
// such as for a login, or the user has closed its pane.
func agentRuns(c *client.Client, pane state.ID, err error) bool {
	if refusedWith(err, api.CodeAgentBlocked) {
		return true
	}
	_, tab := findPane(c, pane)
	return tab == nil || c.Pane(pane).Agent != ""
}

func (m *Model) agentFailed(a api.Integration, err error) {
	text := clean(a.Name, false) + " did not start: " + clean(why(err), false)
	if m.free() {
		m.inform("Agent not started", text)
	} else {
		m.hintRefused(text)
	}
	m.relayout()
}

// freeAgentName is the id of an agent, numbered if another one of the session has it. Every agent that is started
// needs a name.
func freeAgentName(c *client.Client, id string) string {
	taken := map[string]bool{}
	for _, sp := range c.Spaces() {
		for _, t := range sp.Tabs {
			if t.Pane.AgentName != "" {
				taken[t.Pane.AgentName] = true
			}
		}
	}
	name := id
	for n := 2; taken[name]; n++ {
		name = id + "-" + strconv.Itoa(n)
	}
	return name
}

// newTabMenu is the menu of the button for a new tab in a group.
func (m *Model) newTabMenu(stack state.ID, x, y int) {
	sp, tab := m.tab(m.client.ActiveTab(stack))
	if tab == nil {
		return
	}
	space, group := sp.ID, tab.Group
	m.openMenu(x, y, func(m *Model) bool { return !m.hasStack(stack) }, []entry{
		{label: "New tab", run: func(m *Model) { m.newTabIn(space, group, stack) }, key: m.boundKey(actNewTab, 0)},
		m.newAgentEntry(agentPlace{space, group, stack}),
	})
}

func (m *Model) newAgentEntry(at agentPlace) entry {
	return entry{label: newAgentTitle, run: func(m *Model) { m.newAgentIn(at) }, key: m.boundKey(actNewAgent, 0)}
}
