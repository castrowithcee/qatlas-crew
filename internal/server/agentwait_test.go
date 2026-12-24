// Test cases follow herdr (tests/cli/agent_wait.rs, tests/cli/agents.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func reportOf(app, status string) string {
	return "\x1b]7501;state=" + status + ":app=" + app + "\x1b\\"
}

// status waits until the agent in target has a status.
func (c *testClient) agentIn(target, want string) (a api.AgentInfo) {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, target+" to be "+want, func() bool {
		return c.call(api.MethodAgentGet, api.AgentTarget{Target: target}, &a) == nil && a.Status == want
	})
	return a
}

type waited struct {
	agent api.AgentInfo
	err   error
}

// waitingAgent sends agent.wait and returns once the server has registered it.
func (s *testServer) waitingAgent(c *testClient, made api.Created, p api.AgentWait) <-chan waited {
	s.t.Helper()
	count := func() int {
		pn := s.pane(made.Pane)
		if pn == nil {
			return 0
		}
		pn.infoMu.Lock()
		defer pn.infoMu.Unlock()
		return len(pn.agentWaits)
	}
	before := count()
	ch := make(chan waited, 1)
	go func() {
		var w waited
		w.err = c.call(api.MethodAgentWait, p, &w.agent)
		ch <- w
	}()
	testutil.WaitFor(s.t, deadline, "the wait", func() bool { return count() > before })
	return ch
}

func wantStatus(t *testing.T, ch <-chan waited, status string) api.AgentInfo {
	t.Helper()
	w := <-ch
	if w.err != nil || w.agent.Status != status {
		t.Errorf("wait: %+v, want %s", w, status)
	}
	return w.agent
}

// agentPane starts a pane without a view whose agent has a status.
func agentPane(t *testing.T, status string) (*testServer, *testClient, api.Created, *fakeTerm) {
	t.Helper()
	s, c, made, term := script(t)
	term.print(t, reportOf("claude-code", status))
	c.agentIn("claude", status)
	return s, c, made, term
}

func TestAgentWaitSeesAStatusThatIsThere(t *testing.T) {
	_, c, _, _ := agentPane(t, "blocked")
	for _, until := range [][]string{nil, {api.AgentBlocked}, {api.AgentIdle, api.AgentBlocked}} {
		var a api.AgentInfo
		c.must(api.MethodAgentWait, api.AgentWait{Target: "claude", Until: until, TimeoutMS: 1}, &a)
		if a.Status != api.AgentBlocked || a.Agent != "claude" || a.Short != "w1:p1" {
			t.Errorf("until %v: %+v", until, a)
		}
	}
	c.wantCode(api.CodeTimeout, api.MethodAgentWait,
		api.AgentWait{Target: "claude", Until: []string{api.AgentWorking}, TimeoutMS: 1})
	for _, p := range []api.AgentWait{
		{Target: "claude", Until: []string{"ready"}}, {Target: "claude", TimeoutMS: -1},
	} {
		c.wantCode(api.CodeInvalid, api.MethodAgentWait, p)
	}
	c.wantCode(api.CodeNotFound, api.MethodAgentWait, api.AgentWait{Target: "codex"})
}

func TestAgentWaitSeesAShortStatus(t *testing.T) {
	s, c, made, term := agentPane(t, "working")
	ch := s.waitingAgent(c, made, api.AgentWait{Target: "claude", Until: []string{api.AgentBlocked}})
	// Gone again before the waiting goroutine can look.
	term.print(t, reportOf("claude-code", "blocked")+reportOf("claude-code", "working"))
	wantStatus(t, ch, api.AgentBlocked)
}

func TestAgentWaitForDone(t *testing.T) {
	s, c, made, term := agentPane(t, "working")
	ch := s.waitingAgent(c, made, api.AgentWait{Target: "claude", Until: []string{api.AgentDone}})
	term.print(t, reportOf("claude-code", "idle"))
	wantStatus(t, ch, api.AgentDone)
	// Unseen, so it is there at once, and it is not idle.
	var a api.AgentInfo
	c.must(api.MethodAgentWait, api.AgentWait{Target: "claude", TimeoutMS: 1}, &a)
	if a.Status != api.AgentDone {
		t.Errorf("unseen: %+v", a)
	}
	idle := api.AgentWait{Target: "claude", Until: []string{api.AgentIdle}, TimeoutMS: 1}
	c.wantCode(api.CodeTimeout, api.MethodAgentWait, idle)
	// Somebody looks: done becomes idle.
	idle.TimeoutMS = 0
	ch = s.waitingAgent(c, made, idle)
	s.attach(80, 24)
	wantStatus(t, ch, api.AgentIdle)
}

func TestAgentWaitEndsWithTheAgent(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *testClient, api.Created, *fakeTerm){
		"gone": func(t *testing.T, _ *testClient, _ api.Created, term *fakeTerm) {
			term.print(t, reportOf("claude-code", "clear"))
		},
		"another": func(t *testing.T, _ *testClient, _ api.Created, term *fakeTerm) {
			term.print(t, reportOf("codex", "idle"))
		},
		"exit": func(_ *testing.T, _ *testClient, _ api.Created, term *fakeTerm) { term.exit(pty.Result{}) },
		"close": func(_ *testing.T, c *testClient, m api.Created, _ *fakeTerm) {
			c.must(api.MethodPaneClose, api.Target{ID: m.Pane}, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, c, made, term := agentPane(t, "working")
			ch := s.waitingAgent(c, made, api.AgentWait{Target: "claude"})
			end(t, c, made, term)
			if w := <-ch; codeOf(w.err) != api.CodeAgentEnded {
				t.Errorf("wait: %+v", w)
			}
		})
	}
}

func TestAgentWaitStaysWithItsPane(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c := s.connect()
	var first, second api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &first)
	term := starter.next(t)
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: first.Pane, Direction: api.Right}, &second)
	other := starter.next(t)
	c.must(api.MethodPaneRename, api.Rename{ID: first.Pane, Name: "worker"}, nil)
	term.print(t, reportOf("claude-code", "working"))
	c.agentIn("worker", api.AgentWorking)

	ch := s.waitingAgent(c, first, api.AgentWait{Target: "worker"})
	// The name moves to another agent: the wait goes on with its own.
	c.must(api.MethodPaneRename, api.Rename{ID: first.Pane, Name: "reviewer"}, nil)
	c.must(api.MethodPaneRename, api.Rename{ID: second.Pane, Name: "worker"}, nil)
	other.print(t, reportOf("claude-code", "blocked"))
	c.agentIn("worker", api.AgentBlocked)
	select {
	case w := <-ch:
		t.Fatalf("another pane ended the wait: %+v", w)
	default:
	}
	term.print(t, reportOf("claude-code", "blocked"))
	if a := wantStatus(t, ch, api.AgentBlocked); a.Pane != first.Pane || a.Name != "reviewer" {
		t.Errorf("agent: %+v", a)
	}
}

func TestAgentWaitEndsWithItsConnection(t *testing.T) {
	s, _, made, _ := agentPane(t, "working")
	other := s.connect()
	ch := s.waitingAgent(other, made, api.AgentWait{Target: "claude"})
	other.conn.Close()
	<-ch
	testutil.WaitFor(t, deadline, "the wait to end", func() bool {
		pn := s.pane(made.Pane)
		pn.infoMu.Lock()
		defer pn.infoMu.Unlock()
		return len(pn.agentWaits) == 0
	})
}

func TestAgentTargets(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c := s.connect()
	var list api.Agents
	c.must(api.MethodAgentList, nil, &list)
	if list.Agents == nil || len(list.Agents) != 0 {
		t.Errorf("empty list: %+v", list)
	}
	var first, second api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &first)
	term := starter.next(t)
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: first.Pane, Direction: api.Right}, &second)
	other := starter.next(t)
	c.wantCode(api.CodeNotFound, api.MethodAgentGet, api.AgentTarget{Target: "w1:p1"}) // no agent there
	term.say(t, "hello\r\n"+reportOf("claude-code", "idle"))
	other.print(t, reportOf("claude-code", "working"))
	c.agentIn("w1:p1", api.AgentIdle)
	c.agentIn(string(second.Pane), api.AgentWorking)
	c.must(api.MethodAgentList, nil, &list)
	if len(list.Agents) != 2 || list.Agents[0].Pane != first.Pane || list.Agents[1].Pane != second.Pane {
		t.Errorf("list: %+v", list)
	}
	c.wantCode(api.CodeAmbiguous, api.MethodAgentGet, api.AgentTarget{Target: "claude"})
	c.wantCode(api.CodeNotFound, api.MethodAgentGet, api.AgentTarget{Target: "missing"})
	c.wantCode(api.CodeNotFound, api.MethodAgentGet, api.AgentTarget{})
	c.must(api.MethodPaneRename, api.Rename{ID: second.Pane, Name: "claude"}, nil)
	var a api.AgentInfo
	c.must(api.MethodAgentGet, api.AgentTarget{Target: "claude"}, &a) // a name goes before the agent id
	if a.Pane != second.Pane {
		t.Errorf("by name: %+v", a)
	}

	var text api.PaneText
	c.must(api.MethodAgentRead, api.AgentRead{Target: "w1:p1"}, &text)
	if !strings.Contains(text.Text, "hello") {
		t.Errorf("read: %q", text.Text)
	}
	c.wantCode(api.CodeInvalid, api.MethodAgentRead, api.AgentRead{Target: "w1:p1", Source: "all"})
	c.must(api.MethodAgentSendKeys, api.AgentSendKeys{Target: "w1:p1", Keys: []api.Key{{Code: api.KeyEnter}}}, nil)
	term.waitInput(t, "\r")
	c.wantCode(api.CodeInvalid, api.MethodAgentSendKeys, api.AgentSendKeys{Target: "w1:p1"})
	c.wantCode(api.CodeNotAttached, api.MethodAgentFocus, api.AgentTarget{Target: "w1:p1"})
	s.attach(80, 24)
	c.must(api.MethodAgentFocus, api.AgentTarget{Target: "w1:p1"}, &a)
	if !a.Focused || a.Pane != first.Pane {
		t.Errorf("focus: %+v", a)
	}
}

func TestAgentDetection(t *testing.T) {
	_, c, _, term := script(t)
	term.say(t, "one\r\ntwo\r\n"+reportOf("claude-code", "working"))
	c.agentIn("claude", api.AgentWorking)
	var text api.PaneText
	c.must(api.MethodAgentRead, api.AgentRead{Target: "claude", Source: api.AgentSourceDetection}, &text)
	if text.Text != "one\ntwo" || text.Truncated {
		t.Errorf("detection: %+v", text)
	}
	c.must(api.MethodAgentRead, api.AgentRead{Target: "claude", Source: api.AgentSourceDetection, Lines: 1}, &text)
	if text.Text != "two" || !text.Truncated {
		t.Errorf("last line: %+v", text)
	}
	var seen api.AgentDetection
	c.must(api.MethodAgentExplain, api.AgentTarget{Target: "claude"}, &seen)
	if seen.Agent != "claude" || seen.State != api.AgentWorking || seen.Screen != "one\ntwo" ||
		seen.Skipped != api.SkipSelfReport {
		t.Errorf("explain: %+v", seen)
	}
	c.wantCode(api.CodeNotFound, api.MethodAgentExplain, api.AgentTarget{Target: "codex"})
}
