// Test cases follow herdr (tests/cli/agents.rs, tests/cli/agent_transport.rs,
// src/platform/mod.rs, src/platform/windows.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// startAgents starts a server with a pane whose shell waits for a command.
func startAgents(t *testing.T, times AgentTimes) (*testServer, *testClient, api.Created, *fakeTerm) {
	t.Helper()
	addr, starter := testAddr(t), newFake()
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, starter, addr, l, nil, func(o *Options) { o.AgentTimes = times })
	c := s.connect()
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &made)
	term := starter.next(t)
	term.front(shellProgram)
	return s, c, made, term
}

// starting calls agent.start and returns once the command was typed.
func starting(t *testing.T, c *testClient, term *fakeTerm, p api.AgentStart) <-chan waited {
	t.Helper()
	ch := make(chan waited, 1)
	go func() {
		var w waited
		w.err = c.call(api.MethodAgentStart, p, &w.agent)
		ch <- w
	}()
	term.waitInput(t, "claude --flag\r")
	return ch
}

func claudeIn(pane state.ID) api.AgentStart {
	return api.AgentStart{Name: "worker", Kind: "claude-code", Pane: pane, Args: []string{"--flag"}}
}

func TestAgentStart(t *testing.T) {
	s, c, made, term := startAgents(t, AgentTimes{})
	c.must(api.MethodPaneRename, api.Rename{ID: made.Pane, Name: "shell-pane"}, nil)
	ch := starting(t, c, term, claudeIn(made.Pane))
	// Nobody else can take the name or the pane meanwhile.
	var other api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, &other)
	c.wantCode(api.CodeNameTaken, api.MethodAgentStart, claudeIn(other.Pane))
	second := claudeIn(made.Pane)
	second.Name = "second"
	c.wantCode(api.CodePaneBusy, api.MethodAgentStart, second)
	c.must(api.MethodPaneMove, api.PaneMove{Pane: made.Pane, NewSpace: true}, nil)
	term.front(claudeProgram)
	testutil.WaitFor(t, deadline, "the agent", func() bool {
		return c.call(api.MethodAgentGet, api.AgentTarget{Target: "claude"}, nil) == nil
	})
	c.wantCode(api.CodeAgentNotReady, api.MethodAgentPrompt, api.AgentPrompt{Target: "claude", Text: "too early"})
	c.wantCode(api.CodeAgentNotReady, api.MethodAgentRename, api.AgentRename{Target: "claude", Name: "early"})
	term.print(t, reportOf("claude-code", "working")+reportOf("claude-code", "idle"))
	w := <-ch
	if w.err != nil || w.agent.AgentName != "worker" || w.agent.Agent != "claude" || w.agent.Pane != made.Pane ||
		w.agent.Name != "shell-pane" {
		t.Fatalf("started: %+v", w)
	}
	c.wantCode(api.CodeNameTaken, api.MethodAgentStart, claudeIn(made.Pane))
	c.wantCode(api.CodePaneBusy, api.MethodAgentStart, second)
	if got := term.typed(); strings.Count(got, "claude") != 1 || s.nameIn(made.Pane) != "worker" {
		t.Errorf("typed %q, name %q", got, s.nameIn(made.Pane))
	}
}

// A script starts the next agent as soon as the last one has ended.
func TestAgentStartAfterTheEnd(t *testing.T) {
	s, c, made, term := startAgents(t, AgentTimes{})
	term.front(claudeProgram)
	testutil.WaitFor(t, deadline, "the agent", func() bool {
		return c.call(api.MethodAgentRename, api.AgentRename{Target: "claude", Name: "worker"}, nil) == nil
	})
	term.front(shellProgram)
	ch := starting(t, c, term, claudeIn(made.Pane))
	term.front(claudeProgram)
	term.print(t, reportOf("claude-code", "idle"))
	if w := <-ch; w.err != nil || s.nameIn(made.Pane) != "worker" {
		t.Errorf("started: %+v, name %q", w, s.nameIn(made.Pane))
	}
}

func TestAgentStartFails(t *testing.T) {
	for name, test := range map[string]struct {
		play func(*testing.T, *fakeTerm)
		code string
		name string // left behind
	}{
		"another agent": {func(t *testing.T, term *fakeTerm) {
			term.front(codexProgram)
		}, api.CodeAgentKind, ""},
		"a question": {func(t *testing.T, term *fakeTerm) {
			term.front(claudeProgram)
			term.print(t, reportOf("claude-code", "blocked"))
		}, api.CodeAgentBlocked, "worker"},
		"the pane closes": {func(t *testing.T, term *fakeTerm) { term.exit(pty.Result{}) }, api.CodePaneEnded, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s, c, made, term := startAgents(t, AgentTimes{})
			ch := starting(t, c, term, claudeIn(made.Pane))
			test.play(t, term)
			if w := <-ch; codeOf(w.err) != test.code {
				t.Errorf("start: %+v, want %s", w, test.code)
			}
			if got := s.nameIn(made.Pane); got != test.name {
				t.Errorf("the name is %q, want %q", got, test.name)
			}
		})
	}
}

func TestAgentStartTimeoutFreesTheName(t *testing.T) {
	s, c, made, term := startAgents(t, AgentTimes{})
	p := claudeIn(made.Pane)
	p.TimeoutMS = 1
	c.wantCode(api.CodeTimeout, api.MethodAgentStart, p)
	if got := s.nameIn(made.Pane); got != "" {
		t.Errorf("the name is %q", got)
	}
	term.front(claudeProgram)
	term.print(t, reportOf("claude-code", "idle"))
	c.agentIn("claude", api.AgentIdle)
	if a := c.rename("claude", "worker"); a.AgentName != "worker" {
		t.Errorf("reused: %+v", a)
	}
}

func TestAgentStartNeedsAWaitingShell(t *testing.T) {
	s, c, made, term := startAgents(t, AgentTimes{Shell: time.Millisecond})
	pn := s.pane(made.Pane)
	for name, job := range map[string][]pty.Process{
		"another program":          {{Name: "sleep", Args: []string{"sleep", "5"}, Own: true}},
		"a program of the shell":   {{Name: "vim", Args: []string{"vim"}}},
		"a shell with start files": {shellProgram, {Name: "helper", Args: []string{"helper"}}},
		"a shell with a script":    {{Name: "sh", Args: []string{"/bin/sh", "setup"}, Own: true}},
	} {
		term.front(job...)
		if shell, err := pn.waitingShell(); shell != "" || err != nil {
			t.Errorf("%s: %q, %v", name, shell, err)
		}
		c.wantCode(api.CodePaneBusy, api.MethodAgentStart, claudeIn(made.Pane))
	}
	if got := term.typed(); got != "" || s.nameIn(made.Pane) != "" {
		t.Errorf("typed %q, name %q", got, s.nameIn(made.Pane))
	}
	term.front(shellProgram)
	if shell, err := pn.waitingShell(); shell != "sh" || err != nil {
		t.Errorf("the shell: %q, %v", shell, err)
	}

	// An agent that is stopped behind the shell. One without a program would only last until the next look.
	look := func(what string, cond func(*agent.Tracker) bool) {
		t.Helper()
		testutil.WaitFor(t, deadline, what, func() bool {
			pn.infoMu.Lock()
			defer pn.infoMu.Unlock()
			return cond(pn.tracker)
		})
	}
	running := claudeProgram
	running.ID = pty.ProcessID{PID: 21, Start: 7000}
	term.front(running)
	term.print(t, reportOf("claude-code", "idle"))
	look("the look at the agent", func(a *agent.Tracker) bool { return a.Detected() == "claude" })
	c.agentIn("claude", api.AgentIdle)
	term.place(running.ID, pty.Behind)
	term.front(shellProgram)
	term.print(t, "$ ")
	look("the look at the shell", (*agent.Tracker).Behind)
	if shell, _ := pn.waitingShell(); shell != "" {
		t.Errorf("%q waits next to an agent", shell)
	}
}

func TestAgentStartRefuses(t *testing.T) {
	_, c, made, term := startAgents(t, AgentTimes{})
	for name, change := range map[string]func(*api.AgentStart){
		"kind":     func(p *api.AgentStart) { p.Kind = "bash" },
		"name":     func(p *api.AgentStart) { p.Name = "reviewer one" },
		"no name":  func(p *api.AgentStart) { p.Name = "" },
		"tab":      func(p *api.AgentStart) { p.Args = []string{"tab\tcompletion"} },
		"escape":   func(p *api.AgentStart) { p.Args = []string{"escape\x1b[201~"} },
		"too long": func(p *api.AgentStart) { p.TimeoutMS = 300001 },
		"negative": func(p *api.AgentStart) { p.TimeoutMS = -1 },
	} {
		p := claudeIn(made.Pane)
		change(&p)
		if err := c.call(api.MethodAgentStart, p, nil); codeOf(err) != api.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	c.wantCode(api.CodeNotFound, api.MethodAgentStart, claudeIn("pn_zz"))
	if got := term.typed(); got != "" {
		t.Errorf("typed %q", got)
	}
}

// look finds an agent that ends before it is ready, though it looks idle then.
func TestAgentStartSeesTheEnd(t *testing.T) {
	s, _, made, term := agentPane(t, "working")
	l := &agentLaunch{s: s.Server, pane: s.pane(made.Pane), name: "worker", kind: "claude"}
	var seen uint64
	if ready, err := l.look(&seen); ready || err != nil || seen == 0 {
		t.Fatalf("at work: %v, %v, run %d", ready, err, seen)
	}
	term.print(t, reportOf("claude-code", "clear"))
	testutil.WaitFor(t, deadline, "the end", func() bool {
		ready, err := l.look(&seen)
		if ready || err != nil && !errors.Is(err, errAgentEnded) {
			t.Fatalf("after the end: %v, %v", ready, err)
		}
		return err != nil
	})
}

func TestShellCommand(t *testing.T) {
	argv := []string{"pi", "", "two words", "a'b", "$HOME", "semi;colon", "@options", "--model", "100%"}
	script := "if((Get-Command pi -ErrorAction SilentlyContinue).CommandType -eq 'ExternalScript')" +
		"{& pi '' 'two words' 'a''b' '$HOME' 'semi;colon' '@options' --model '100%'}" +
		`else{Start-Process -FilePath pi -ArgumentList '"" "two words" a''b $HOME semi;colon @options --model 100%'` +
		" -NoNewWindow -Wait}"
	for _, test := range []struct{ shell, goos, want string }{
		{"bash", "linux", `pi '' 'two words' 'a'\''b' '$HOME' 'semi;colon' '@options' --model '100%'`},
		{"fish", "darwin", `pi '' 'two words' 'a\'b' '$HOME' 'semi;colon' '@options' --model '100%'`},
		{"pwsh", "linux", `pi '' 'two words' 'a''b' '$HOME' 'semi;colon' '@options' --model '100%'`},
		{"PowerShell", "windows", script},
		{"cmd", "windows", "powershell.exe -NoLogo -NoProfile -EncodedCommand " + encodedScript(script)},
	} {
		if got, err := shellCommand(argv, test.shell, test.goos); err != nil || got != test.want {
			t.Errorf("%s: %v\n%s\nwant\n%s", test.shell, err, got, test.want)
		}
	}
	for _, shell := range []string{"bash", "cmd", "nu"} { // as a person would type it
		if got, err := shellCommand([]string{"claude", "--model", "opus"}, shell, "windows"); err != nil || got != "claude --model opus" {
			t.Errorf("%s: %q, %v", shell, got, err)
		}
	}
	if got, err := shellCommand(argv, "nu", "linux"); !errors.Is(err, state.ErrInvalid) {
		t.Errorf("an unknown shell: %q, %v", got, err)
	}
	if got := encodedScript("& ä"); got != "JgAgAOQA" {
		t.Errorf("encoded: %q", got)
	}
	for in, want := range map[string]string{`a"b`: `"a\"b"`, `a b\`: `"a b\\"`, `a\b`: `a\b`, `x\" y`: `"x\\\" y"`} {
		if got := commandLineArg(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
