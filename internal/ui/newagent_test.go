package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// withAgents gives the machine of the server agents and has it start them, or refuse to with a code.
func withAgents(server *clienttest.Server, code string) {
	server.Answer(api.MethodIntegrationList, func(json.RawMessage) (any, string) {
		return api.Integrations{Integrations: []api.Integration{
			{ID: "claude", Name: "Claude Code", State: api.IntegrationInstalled},
			{ID: "codex", Name: "Codex", State: api.IntegrationAvailable},
			{ID: "pi", Name: "Pi", State: api.IntegrationNotFound},
		}}, ""
	})
	server.Answer(api.MethodPathOf, func(json.RawMessage) (any, string) {
		return api.FullPath{Path: "/work/api"}, ""
	})
	server.Answer(api.MethodAgentStart, func(json.RawMessage) (any, string) {
		if code != "" {
			return "no answer", code
		}
		return api.AgentInfo{}, ""
	})
}

// requested returns the arguments of the request with the method.
func requested[T any](f *fixture, all []clienttest.Request, method string) (out T) {
	f.t.Helper()
	i := slices.IndexFunc(all, func(r clienttest.Request) bool { return r.Method == method })
	if i < 0 {
		f.t.Fatalf("no %s", method)
	}
	if err := json.Unmarshal([]byte(all[i].Params), &out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func TestNewAgentStartsInANewTab(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	withAgents(f.server, "")
	f.rightClick("new")
	f.wantEntries("New tab", newAgentTitle)
	f.choose(newAgentTitle)
	f.snapshot("new_agent")
	if got := f.commandIDs(); !slices.Equal(got, []string{"claude", "codex"}) {
		t.Fatalf("offers %q", got)
	}
	f.on("row:codex")
	f.settle()
	sent := f.server.Requests()
	if tab := requested[api.TabCreate](f, sent, api.MethodTabCreate); tab.Dir != "/work/api" || !tab.Focus {
		t.Errorf("tab %+v", tab)
	}
	if got := requested[api.AgentStart](f, sent, api.MethodAgentStart); got.Kind != "codex" || got.Name != "codex" || got.Pane == "" {
		t.Errorf("start %+v", got)
	}
	if !f.model.free() {
		t.Errorf("something is said\n%s", f.screen())
	}

	f.model.do(actNewAgent)
	f.settle()
	if got := f.commandIDs(); !slices.Equal(got, []string{"codex", "claude"}) {
		t.Errorf("the last one is not the first: %q", got)
	}
}

func TestNewAgentStartsBeside(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	withAgents(f.server, "")
	stack := f.model.client.Stack()
	f.model.do(actNewAgent)
	f.settle()
	f.press("tab", "enter")
	f.settle()
	f.settle()
	sent := f.server.Requests()
	tab := requested[api.TabCreate](f, sent, api.MethodTabCreate)
	if split := requested[api.StackSplitTab](f, sent, api.MethodStackSplitTab); split.Stack != stack || tab.Dir != "/work/api" {
		t.Errorf("tab %+v beside %+v", tab, split)
	}
	if got := requested[api.AgentStart](f, sent, api.MethodAgentStart); got.Kind != "claude" {
		t.Errorf("start %+v", got)
	}
	if f.model.client.Stack() == stack || len(f.model.space().Stacks()) != 2 {
		t.Errorf("it does not show in a group of its own")
	}
}

func TestNewAgentWithoutTheFolder(t *testing.T) {
	for code, starts := range map[string]bool{api.CodeUnknownMethod: true, api.CodeInvalid: false} {
		f := start(t, wide, 30, threeTabs)
		withAgents(f.server, "")
		f.server.Answer(api.MethodPathOf, func(json.RawMessage) (any, string) { return "no folder", code })
		f.model.do(actNewAgent)
		f.settle()
		f.press("enter")
		f.settle()
		if got := slices.Contains(clienttest.Methods(f.server.Requests()), api.MethodAgentStart); got != starts {
			t.Errorf("%s: starts %t", code, got)
		}
		if f.model.free() != starts {
			t.Errorf("%s:\n%s", code, f.screen())
		}
	}
}

// Every id exists on both machines.
func TestNewAgentStaysOnItsMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		withAgents(f.servers["one"], "")
		f.send(does(func(m *Model) { m.showMachine(f.id("one"), destination{}) }))
		f.settle()
		f.model.do(actNewAgent)
		f.settle()
		f.send(keys("enter")...)
		f.send(does(func(m *Model) { m.showMachine(machines.Own, destination{}) }))
		f.settle()
		f.settle()
		if got := clienttest.Methods(f.servers["one"].Requests()); !slices.Contains(got, api.MethodAgentStart) {
			t.Errorf("it did not start: %q", got)
		}
		if got := clienttest.Methods(f.servers[""].Requests()); slices.Contains(got, api.MethodAgentStart) {
			t.Errorf("it started on another machine: %q", got)
		}
	})
}

func TestNewAgentFromTheNameOfATab(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	withAgents(f.server, "")
	f.on("new")
	f.on("choice:1")
	f.asks(newAgentTitle)
}

func TestNewAgentOfASpace(t *testing.T) {
	f := start(t, wide, 30, threeSpaces)
	withAgents(f.server, "")
	other := f.model.client.Spaces()[2].ID
	f.rightClick("space:" + string(other))
	f.choose(newAgentTitle)
	f.settle()
	f.press("enter")
	f.settle()
	sent := f.server.Requests()
	if tab := requested[api.TabCreate](f, sent, api.MethodTabCreate); tab.Space != other {
		t.Errorf("in %q, want %q", tab.Space, other)
	}
}

func TestNewAgentSaysWhatFails(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	withAgents(f.server, "timeout")
	f.model.do(actNewAgent)
	f.settle()
	f.press("enter")
	f.settle()
	f.shows(true, "Agent not started", "Claude Code did not start: no answer")

	f = start(t, wide, 30, threeTabs)
	withAgents(f.server, api.CodeAgentBlocked) // it asks in its own pane
	f.model.do(actNewAgent)
	f.settle()
	f.press("enter")
	f.settle()
	if !f.model.free() {
		t.Errorf("a question of the agent is no failure\n%s", f.screen())
	}
}

func TestNewAgentWithoutAgents(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	f.server.Answer(api.MethodIntegrationList, func(json.RawMessage) (any, string) { return api.Integrations{}, "" })
	f.model.do(actNewAgent)
	f.settle()
	f.shows(true, "No agent was found on this machine.")
	f.press("enter")
	f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	if strings.Contains(f.screen(), newAgentTitle) {
		t.Error("it stays open")
	}
}

func TestNewAgentGetsAFreeName(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	pane := f.model.client.Focused()
	f.server.Change(func(s *state.Session) { _ = s.NameAgent(pane, "claude") })
	f.settle()
	if got := freeAgentName(f.client, "claude"); got != "claude-2" {
		t.Errorf("name %q", got)
	}
}
