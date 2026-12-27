package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// sent records what the field holds whenever Enter reaches the agent.
func (p *promptTest) sent() *[]string {
	var texts []string
	p.onInput(func(s string) {
		if s == "\r" {
			texts = append(texts, p.term.text())
		}
	})
	return &texts
}

func (p *promptTest) waitText(want string) {
	p.Helper()
	testutil.WaitFor(p, deadline, "the field "+want, func() bool { return p.term.text() == want })
}

// pastes returns how often something was pasted.
func (p *promptTest) pastes() (n int) {
	p.term.with(func(a *fakeagent.Agent) { n = len(a.Pastes) })
	return n
}

// wantSent checks that exactly want was sent off, once, and that no text is kept.
func (p *promptTest) wantSent(sent *[]string, want string) {
	p.Helper()
	if _, submits := p.submitted(); submits != 1 || len(*sent) != 1 || unixLines((*sent)[0]) != want {
		p.Errorf("sent %d times %q, want %q once", submits, *sent, want)
	}
	if kept := p.kept(); len(kept) != 0 {
		p.Errorf("kept %q", kept)
	}
}

func TestPromptSend(t *testing.T) {
	for _, program := range []pty.Process{claudeProgram, codexProgram} {
		for name, text := range map[string]string{"new text": manyLines, "as opened": "old text"} {
			t.Run(program.Name+" "+name, func(t *testing.T) {
				t.Parallel()
				p := startPrompt(t)
				p.play(program, "old text", 60)
				opened := p.open()
				p.term.with(func(a *fakeagent.Agent) { a.Pastes = nil })
				sent := p.sent()
				p.c.must(api.MethodPromptSend, api.PromptSend{Pane: p.pane, State: opened.State, Text: text}, nil)
				p.waitText("")
				if pastes := p.pastes(); name == "as opened" && pastes != 0 {
					t.Errorf("%d pastes for an unchanged text", pastes)
				}
				p.wantSent(sent, text)
			})
		}
	}
}

func TestPromptSendOfAnUnreadableField(t *testing.T) {
	p := startPrompt(t)
	p.term.front(geminiProgram)
	p.term.with(func(a *fakeagent.Agent) {
		a.Unfolded = true
		a.Set("old ")
	})
	p.waitAgent("gemini")
	p.c.waitScreen(p.pane, "old")
	sent := p.sent()
	p.c.must(api.MethodPromptSend, api.PromptSend{Pane: p.pane, Text: manyLines}, nil)
	p.waitText("")
	p.wantSent(sent, "old "+manyLines)
}

func TestPromptSendRefused(t *testing.T) {
	ask := func(p *promptTest) {
		p.term.with(func(a *fakeagent.Agent) { a.Dialog = strings.Repeat("─", 58) + "\n Esc to cancel · Enter to select" })
		p.c.waitScreen(p.pane, "Esc to cancel")
	}
	for name, tc := range map[string]failure{
		"field has changed": {code: api.CodePromptRefused, says: "changed", before: func(p *promptTest) {
			p.c.typeText(p.pane, "x")
			p.c.waitScreen(p.pane, "oldx")
		}},
		"agent asks": {code: api.CodePromptRefused, says: "answer", before: ask},
		"agent says it is blocked": {code: api.CodePromptRefused, says: "answer", before: func(p *promptTest) {
			p.says("blocked")
		}},
		"program has ended": {code: api.CodeNoAgent, says: "no agent", before: func(p *promptTest) {
			p.term.front(shellProgram)
		}},
		"too long": {code: api.CodePromptRefused, says: "too long", text: strings.Repeat("x", maxPrompt+1)},
	} {
		for _, readable := range []bool{true, false} {
			if !readable && name == "field has changed" {
				continue
			}
			t.Run(name+map[bool]string{false: " pasted"}[readable], func(t *testing.T) {
				t.Parallel()
				refusedSend(t, tc, readable)
			})
		}
	}
}

// refusedSend expects that nothing is pasted or sent and that the text is kept.
func refusedSend(t *testing.T, tc failure, readable bool) {
	p := startPrompt(t)
	p.term.with(func(a *fakeagent.Agent) { a.Set("old") })
	p.c.waitScreen(p.pane, "old")
	send := api.PromptSend{Pane: p.pane, Text: manyLines}
	if readable {
		send.State = p.open().State
	}
	if tc.before != nil {
		tc.before(p)
	}
	if tc.text != "" {
		send.Text = tc.text
	}
	held := p.term.text()
	p.term.with(func(a *fakeagent.Agent) { a.Pastes = nil })
	err := p.c.call(api.MethodPromptSend, send, nil)
	var e *proto.Error
	if !errors.As(err, &e) || e.Code != tc.code || !strings.Contains(e.Message, tc.says) {
		t.Fatalf("error %v, want %s with %q", err, tc.code, tc.says)
	}
	for file, got := range p.kept() {
		if got != send.Text || !strings.HasSuffix(e.Message, file) {
			t.Errorf("kept %d bytes in %s, the message is %q", len(got), file, e.Message)
		}
	}
	if pastes, submits := p.submitted(); pastes != nil || submits != 0 || p.term.text() != held || len(p.kept()) != 1 {
		t.Errorf("pasted %q, sent %d times, the field holds %q", pastes, submits, p.term.text())
	}
}

func TestPromptSendEmpty(t *testing.T) {
	p := startPrompt(t)
	for _, text := range []string{"", " \n "} {
		p.c.wantCode(api.CodeInvalid, api.MethodPromptSend, api.PromptSend{Pane: p.pane, Text: text})
	}
	p.nothingSent()
}

// A question that comes up between the paste and the Enter leaves the text in the field.
func TestPromptSendMeetsAQuestion(t *testing.T) {
	for _, readable := range []bool{true, false} {
		p := startPrompt(t)
		p.term.with(func(a *fakeagent.Agent) { a.Unfolded = true })
		send := api.PromptSend{Pane: p.pane, Text: manyLines}
		if readable {
			send.State = p.open().State
		}
		p.onInput(func(s string) {
			if strings.Contains(s, "four") {
				p.says("blocked")
			}
		})
		err := p.c.call(api.MethodPromptSend, send, nil)
		if codeOf(err) != api.CodePromptUnsent || !strings.Contains(err.Error(), "not sent off") {
			t.Fatalf("readable %v: %v", readable, err)
		}
		if _, submits := p.submitted(); submits != 0 || unixLines(p.term.text()) != manyLines || len(p.kept()) != 1 {
			t.Errorf("readable %v: sent %d times, the field holds %q", readable, submits, p.term.text())
		}
	}
}

func TestNoOtherInputWhileAPromptIsSent(t *testing.T) {
	p := startPrompt(t, func(o *Options) { o.AgentTimes.Delay = time.Second })
	opened := p.open()
	sent := p.sent()
	writer := p.s.connect()
	send := api.PromptSend{Pane: p.pane, State: opened.State, Text: "new"}
	done := make(chan error, 1)
	go func() { done <- writer.call(api.MethodPromptSend, send, nil) }()
	p.waitText("new") // written, the Enter is still to come
	p.c.wantCode(api.CodePaneBusy, api.MethodPaneInput, api.PaneInput{Pane: p.pane, Data: []byte("x")})
	p.c.wantCode(api.CodePaneBusy, api.MethodPromptSend, send)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	p.waitText("")
	if _, submits := p.submitted(); submits != 1 || len(*sent) != 1 || (*sent)[0] != "new" {
		t.Errorf("sent %d times: %q", submits, *sent)
	}
}
