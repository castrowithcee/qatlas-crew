// Test cases follow herdr (src/app/api/agents.rs, tests/cli/agents.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// submitted returns what was pasted and sent off since the last call.
func (p *promptTest) submitted() (pastes []string, submits int) {
	p.term.with(func(a *fakeagent.Agent) {
		pastes, submits = a.Pastes, a.Submits
		a.Pastes, a.Submits = nil, 0
	})
	return pastes, submits
}

func (p *promptTest) nothingSent() {
	p.Helper()
	if pastes, submits := p.submitted(); pastes != nil || submits != 0 || p.term.text() != "" {
		p.Errorf("pasted %q, sent %d times, in the field %q", pastes, submits, p.term.text())
	}
}

// says lets the agent report its status, and returns once that is known. It
// may be called while the pane sends input.
func (p *promptTest) says(status string) {
	p.term.print(p.T, reportOf("claude-code", status))
	p.term.print(p.T, "") // is taken only after the one before
}

// prompting sends agent.prompt over a connection of its own.
func (p *promptTest) prompting(params api.AgentPrompt) <-chan waited {
	c, ch := p.s.connect(), make(chan waited, 1)
	go func() {
		var w waited
		w.err = c.call(api.MethodAgentPrompt, params, &w.agent)
		ch <- w
	}()
	return ch
}

// onInput runs fn before the agent gets input.
func (p *promptTest) onInput(fn func(string)) {
	p.term.agentMu.Lock()
	defer p.term.agentMu.Unlock()
	p.term.onInput = fn
}

// onEnter runs fn when the agent gets the Enter that sends a prompt off.
func (p *promptTest) onEnter(fn func()) {
	var running sync.WaitGroup
	p.Cleanup(running.Wait) // while the pane still reads
	p.onInput(func(s string) {
		if s == "\r" {
			running.Go(fn) // it prints more than once
		}
	})
}

func TestAgentPromptIsSentOff(t *testing.T) {
	p := startPrompt(t)
	p.says("idle")
	p.c.rename("claude", "reviewer")
	var a api.AgentInfo
	p.c.must(api.MethodAgentPrompt, api.AgentPrompt{Target: "reviewer", Text: manyLines}, &a)
	if pastes, submits := p.submitted(); len(pastes) != 1 || unixLines(pastes[0]) != manyLines || submits != 1 {
		t.Errorf("pasted %q, sent %d times", pastes, submits)
	}
	if a.AgentName != "reviewer" || a.Status != api.AgentIdle {
		t.Errorf("agent: %+v", a)
	}
	// Control characters neither end the paste nor act as keys.
	p.c.must(api.MethodAgentPrompt, api.AgentPrompt{Target: "reviewer", Text: "a\x1b[201~\rb\x03\x15c"}, nil)
	if pastes, submits := p.submitted(); len(pastes) != 1 || unixLines(pastes[0]) != "a[201~\nbc" || submits != 1 {
		t.Errorf("pasted %q, sent %d times", pastes, submits)
	}
	p.says("working")
	p.c.must(api.MethodAgentPrompt, api.AgentPrompt{Target: "reviewer", Text: "at work"}, nil)
	if pastes, submits := p.submitted(); len(pastes) != 1 || submits != 1 {
		t.Errorf("at work: pasted %q, sent %d times", pastes, submits)
	}
	p.s.log.lacks(t, "three", "at work", "201~")
}

func unixLines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

func TestAgentPromptWaits(t *testing.T) {
	p := startPrompt(t, func(o *Options) { o.AgentTimes.Reaction = deadline })
	p.says("idle")
	p.onEnter(func() { p.says("working"); p.says("idle") }) // too short for a look from outside
	w := <-p.prompting(api.AgentPrompt{Target: "claude", Text: "go", Wait: true})
	if w.err != nil || w.agent.Status != api.AgentIdle {
		t.Errorf("until it rests: %+v", w)
	}
	p.onEnter(func() { p.says("working") })
	w = <-p.prompting(api.AgentPrompt{Target: "claude", Text: "go", Wait: true, Until: []string{api.AgentWorking}})
	if w.err != nil || w.agent.Status != api.AgentWorking {
		t.Errorf("until it works: %+v", w)
	}
	// It is at work already.
	p.onEnter(func() { p.says("idle") })
	w = <-p.prompting(api.AgentPrompt{Target: "claude", Text: "go", Wait: true})
	if w.err != nil || w.agent.Status != api.AgentIdle {
		t.Errorf("at work: %+v", w)
	}
	p.onEnter(func() { p.says("blocked") })
	w = <-p.prompting(api.AgentPrompt{Target: "claude", Text: "go", Wait: true})
	if w.err != nil || w.agent.Status != api.AgentBlocked {
		t.Errorf("a question: %+v", w)
	}
	if _, submits := p.submitted(); submits != 4 {
		t.Errorf("sent %d times", submits)
	}
}

func TestAgentPromptWaitEnds(t *testing.T) {
	p := startPrompt(t, func(o *Options) { o.AgentTimes.Reaction = 50 * time.Millisecond })
	p.says("idle")
	params := api.AgentPrompt{Target: "claude", Text: "go", Wait: true}
	if w := <-p.prompting(params); codeOf(w.err) != api.CodePromptStalled {
		t.Errorf("without a reaction: %+v", w)
	}
	params.TimeoutMS = 1
	if w := <-p.prompting(params); codeOf(w.err) != api.CodeTimeout {
		t.Errorf("with less time than that: %+v", w)
	}
	params.TimeoutMS = 0
	p.says("working") // so that it does not have to react
	p.onEnter(func() { p.term.print(t, reportOf("codex", "working")) })
	if w := <-p.prompting(params); codeOf(w.err) != api.CodeAgentEnded {
		t.Errorf("with another agent: %+v", w)
	}
	p.submitted()
}

func TestAgentPromptNeverReachesAQuestion(t *testing.T) {
	p := startPrompt(t)
	params := api.AgentPrompt{Target: "claude", Text: "unrelated"}
	p.says("blocked")
	p.c.wantCode(api.CodeAgentBlocked, api.MethodAgentPrompt, params)
	p.nothingSent()

	// The screen shows it before the status does.
	p.says("idle")
	p.term.with(func(a *fakeagent.Agent) { a.Dialog = strings.Repeat("─", 58) + "\n Esc to cancel · Enter to select" })
	p.c.waitScreen(p.pane, "Esc to cancel")
	p.c.wantCode(api.CodeAgentBlocked, api.MethodAgentPrompt, params)
	p.nothingSent()
	p.term.with(func(a *fakeagent.Agent) { a.Dialog = "" })
	p.c.waitScreen(p.pane, "? for shortcuts")

	// It comes up after the paste: the Enter would answer it.
	p.onInput(func(s string) {
		if strings.Contains(s, "unrelated") {
			p.says("blocked")
		}
	})
	p.c.wantCode(api.CodeAgentBlocked, api.MethodAgentPrompt, params)
	if _, submits := p.submitted(); submits != 0 {
		t.Errorf("sent %d times", submits)
	}
}

func TestAgentPromptSharesTheLock(t *testing.T) {
	p := startPrompt(t)
	p.says("idle")
	pn := p.s.pane(p.pane)
	editor, err := pn.openPrompt(nil)
	if err != nil {
		t.Fatal(err)
	}
	p.c.wantCode(api.CodePaneBusy, api.MethodAgentPrompt, api.AgentPrompt{Target: "claude", Text: "go"})
	p.nothingSent()
	editor.close()

	// One claim lasts from the paste to the Enter, so nobody else can type.
	var claims []*claim
	p.onInput(func(s string) { // called with inMu held
		if c := pn.claim; c.valid() && (s == "\r" || strings.Contains(s, "go")) {
			claims = append(claims, c)
		}
	})
	p.c.must(api.MethodAgentPrompt, api.AgentPrompt{Target: "claude", Text: "go"}, nil)
	p.onInput(nil)
	if len(claims) != 2 || claims[0] != claims[1] {
		t.Errorf("claims at the input: %v", claims)
	}
	if err := p.c.call(api.MethodPaneInput, api.PaneInput{Pane: p.pane, Data: []byte("x")}, nil); err != nil {
		t.Errorf("after the prompt: %v", err)
	}
	p.submitted()
}

func TestAgentPromptRefuses(t *testing.T) {
	p := startPrompt(t)
	p.says("idle")
	for name, params := range map[string]api.AgentPrompt{
		"empty":           {},
		"only control":    {Text: "\x1b\x03"},
		"too long":        {Text: strings.Repeat("x", maxPrompt+1)},
		"until":           {Text: "go", Until: []string{api.AgentIdle}},
		"timeout":         {Text: "go", TimeoutMS: 5},
		"unknown status":  {Text: "go", Wait: true, Until: []string{"ready"}},
		"negative number": {Text: "go", Wait: true, TimeoutMS: -1},
	} {
		params.Target = "claude"
		if err := p.c.call(api.MethodAgentPrompt, params, nil); codeOf(err) != api.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	p.c.wantCode(api.CodeNotFound, api.MethodAgentPrompt, api.AgentPrompt{Target: "missing", Text: "go"})
	p.term.with(func(*fakeagent.Agent) { p.term.modes = fakeagent.PasteOff })
	testutil.WaitFor(t, deadline, "the mode", func() bool {
		pn := p.s.pane(p.pane)
		pn.mu.Lock()
		defer pn.mu.Unlock()
		return !pn.emu.Modes().BracketedPaste
	})
	for _, text := range []string{manyLines, "a\tb"} {
		p.c.wantCode(api.CodePromptRefused, api.MethodAgentPrompt, api.AgentPrompt{Target: "claude", Text: text})
	}
	p.nothingSent()
	p.c.must(api.MethodAgentPrompt, api.AgentPrompt{Target: "claude", Text: "one line"}, nil)
	if _, submits := p.submitted(); submits != 1 {
		t.Errorf("sent %d times", submits)
	}
	p.term.front(pty.Process{Name: "vim", Args: []string{"vim"}}) // before the server has noticed
	p.c.wantCode(api.CodeAgentNotReady, api.MethodAgentPrompt, api.AgentPrompt{Target: "claude", Text: "go"})
	p.nothingSent()
}

// Copilot takes no Enter while it believes that nobody looks.
func TestAgentPromptFocusesCopilot(t *testing.T) {
	_, c, _, term := script(t)
	term.front(pty.Process{Name: "copilot", Args: []string{"copilot"}})
	term.print(t, fakeagent.PasteOn+reportOf("copilot", "idle"))
	c.agentIn("copilot", api.AgentIdle)
	c.must(api.MethodAgentPrompt, api.AgentPrompt{Target: "copilot", Text: "A != B"}, nil)
	if got := term.typed(); got != "\x1b[I\x1b[200~A != B\x1b[201~\r" {
		t.Errorf("typed %q", got)
	}
}

func TestSubmission(t *testing.T) {
	emu, err := vt.New(80, 24, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer emu.Close()
	for _, test := range []struct {
		agent  string
		target vt.Target
		want   string
	}{
		{"codex", vt.TargetConPTY, "A != B\x1b[C"}, {"codex", vt.TargetUnix, "A != B"}, {"claude", vt.TargetConPTY, "A != B"},
	} {
		paste, enter, err := submission(emu, test.agent, "A != B", test.target)
		if err != nil || string(paste) != test.want || string(enter) != "\r" {
			t.Errorf("%s: %q %q %v, want %q", test.agent, paste, enter, err, test.want)
		}
	}
}
