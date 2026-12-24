// Test cases follow herdr (src/app/api/agents.rs, tests/cli/agents.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// nameIn returns the name that the session keeps for the agent of a pane.
func (s *testServer) nameIn(pane state.ID) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, t, err := s.session.FindPane(pane); err == nil {
		return t.Pane(pane).AgentName
	}
	return ""
}

func (s *testServer) waitNoName(pane state.ID) {
	s.t.Helper()
	testutil.WaitFor(s.t, deadline, "the name to be gone", func() bool { return s.nameIn(pane) == "" })
}

func (c *testClient) rename(target, name string) (a api.AgentInfo) {
	c.t.Helper()
	c.must(api.MethodAgentRename, api.AgentRename{Target: target, Name: name}, &a)
	return a
}

// twoAgents starts two panes with an agent in each.
func twoAgents(t *testing.T) (s *testServer, c *testClient, first, second api.Created, term, other *fakeTerm) {
	t.Helper()
	starter := newFake()
	s = startServer(t, starter)
	c = s.connect()
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &first)
	term = starter.next(t)
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: first.Pane, Direction: api.Right}, &second)
	other = starter.next(t)
	term.print(t, reportOf("claude-code", "idle"))
	other.print(t, reportOf("codex", "idle"))
	c.agentIn("w1:p1", api.AgentIdle)
	c.agentIn("w1:p2", api.AgentIdle)
	return s, c, first, second, term, other
}

func TestAgentRename(t *testing.T) {
	s, c, first, second, _, _ := twoAgents(t)
	c.must(api.MethodPaneRename, api.Rename{ID: first.Pane, Name: "shell-pane"}, nil)
	if a := c.rename("w1:p1", "reviewer"); a.AgentName != "reviewer" || a.Name != "shell-pane" {
		t.Errorf("renamed: %+v", a)
	}
	c.wantCode(api.CodeNameTaken, api.MethodAgentRename, api.AgentRename{Target: "w1:p2", Name: "reviewer"})
	c.rename("reviewer", "reviewer") // its own
	for _, name := range []string{"reviewer one", "Reviewer", "w1:p1", string(second.Pane)} {
		c.wantCode(api.CodeInvalid, api.MethodAgentRename, api.AgentRename{Target: "w1:p1", Name: name})
	}
	// The name of an agent goes before that of a pane and the id of an agent.
	c.must(api.MethodPaneRename, api.Rename{ID: first.Pane, Name: "planner"}, nil)
	c.rename("w1:p2", "planner")
	var a api.AgentInfo
	if c.must(api.MethodAgentGet, api.AgentTarget{Target: "planner"}, &a); a.Pane != second.Pane {
		t.Errorf("planner: %+v", a)
	}
	c.rename("planner", "claude")
	if c.must(api.MethodAgentGet, api.AgentTarget{Target: "claude"}, &a); a.Pane != second.Pane {
		t.Errorf("claude: %+v", a)
	}
	if a = c.rename("reviewer", ""); a.AgentName != "" || a.Name != "planner" || s.nameIn(first.Pane) != "" {
		t.Errorf("without a name: %+v", a)
	}
	c.wantCode(api.CodeNotFound, api.MethodAgentRename, api.AgentRename{Target: "reviewer", Name: "other"})
}

func TestAgentNameFollowsTheMove(t *testing.T) {
	_, c, first, _, _, _ := twoAgents(t)
	c.rename("w1:p1", "reviewer")
	c.must(api.MethodPaneMove, api.PaneMove{Pane: first.Pane, NewSpace: true}, nil)
	var a api.AgentInfo
	if c.must(api.MethodAgentGet, api.AgentTarget{Target: "reviewer"}, &a); a.Pane != first.Pane || a.Short != "w2:p1" {
		t.Errorf("after the move: %+v", a)
	}
}

func TestAgentNameEndsWithTheAgent(t *testing.T) {
	s, c, first, _, term, _ := twoAgents(t)
	c.rename("w1:p1", "reviewer")
	term.print(t, reportOf("claude-code", "clear")+reportOf("codex", "idle"))
	testutil.WaitFor(t, deadline, "the other agent", func() bool {
		name, _ := s.pane(first.Pane).agentRun()
		return name == "codex"
	})
	// At once, not only when the session has been told.
	c.wantCode(api.CodeNotFound, api.MethodAgentGet, api.AgentTarget{Target: "reviewer"})
	c.rename("w1:p2", "reviewer")
	s.waitNoName(first.Pane)
	var a api.AgentInfo
	if c.must(api.MethodAgentGet, api.AgentTarget{Target: "reviewer"}, &a); a.Short != "w1:p2" {
		t.Errorf("reused: %+v", a)
	}
}

// A single look that misses the agent does not end it, so its name stays.
func TestAgentNameOutlivesAFalseExit(t *testing.T) {
	s, c, made, term := script(t)
	term.front(claudeProgram)
	pn := s.pane(made.Pane)
	running := func() (ok bool) {
		pn.withAgent(func(t *agent.Tracker) { ok = t.Running("claude") })
		return ok
	}
	testutil.WaitFor(t, deadline, "the agent", running)
	c.rename("claude", "reviewer")
	pn.withAgent(func(t *agent.Tracker) { t.Program(time.Now(), 0, agent.Front{Own: true, Prompt: true}) })
	testutil.WaitFor(t, deadline, "the agent again", running)
	var a api.AgentInfo
	c.must(api.MethodAgentGet, api.AgentTarget{Target: "reviewer"}, &a)
}

func TestAgentNameOutlivesTheServer(t *testing.T) {
	for name, next := range map[string]struct {
		front pty.Process
		keeps bool
	}{"goes on": {claudeProgram, true}, "has ended meanwhile": {shellProgram, false}} {
		t.Run(name, func(t *testing.T) {
			fake := newFake()
			h := startHolder(t, fake, 0)
			s := h.server()
			c, _ := s.attach(80, 24)
			made := c.space(api.Launch{})
			term := fake.next(t)
			term.front(claudeProgram)
			testutil.WaitFor(t, deadline, "the agent", func() bool {
				return c.call(api.MethodAgentGet, api.AgentTarget{Target: "claude"}, nil) == nil
			})
			c.rename("claude", "reviewer")
			s.leave()

			term.front(next.front)
			s = h.server()
			c = s.connect()
			if !next.keeps {
				s.waitNoName(made.Pane)
				return
			}
			var a api.AgentInfo
			testutil.WaitFor(t, deadline, "the agent by its name", func() bool {
				return c.call(api.MethodAgentGet, api.AgentTarget{Target: "reviewer"}, &a) == nil
			})
			if a.Pane != made.Pane || a.AgentName != "reviewer" {
				t.Errorf("after the change: %+v", a)
			}
		})
	}
}

// After a restart that ended the programs, nobody has the name any more.
func TestAgentNameEndsWithTheSession(t *testing.T) {
	dir, fake := t.TempDir(), newFake()
	s := startSaved(t, fake, dir, time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t).print(t, reportOf("claude-code", "idle"))
	c.agentIn("claude", api.AgentIdle)
	c.rename("claude", "reviewer")
	s.stop()
	s = startSaved(t, fake, dir, time.Hour)
	fake.next(t)
	s.waitNoName(made.Pane)
}
