package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const ownText = "first line\n- @some/path: a list\nlast line"

// own claims the pane of an agent at rest for a message of Crew.
func (p *promptTest) own() *promptPane {
	p.Helper()
	name, _ := p.s.pane(p.pane).agentRun()
	p.term.print(p.T, reportOf(name, "idle"))
	p.term.print(p.T, "") // is taken only after the one before
	t, err := p.s.pane(p.pane).ownClaim(0)
	if err != nil {
		p.Fatal(err)
	}
	_, run := p.s.pane(p.pane).agentRun()
	if err := t.waits(run); err != nil {
		p.Fatal(err)
	}
	return t
}

// emptied waits until the screen shows an empty field.
func (p *promptTest) emptied() {
	p.Helper()
	pn := p.s.pane(p.pane)
	agent, _ := pn.agentRun()
	testutil.WaitFor(p, deadline, "an empty field", func() bool {
		pn.mu.Lock()
		defer pn.mu.Unlock()
		s, err := pn.emu.Screen()
		return err == nil && promptedit.Empty(s, promptedit.Kind(agent))
	})
}

func fine() error { return nil }

// wantOwnSent checks that the message alone was sent, and that after is in the field since.
func (p *promptTest) wantOwnSent(sent *[]string, after string) {
	p.Helper()
	p.waitText(after)
	if _, submits := p.submitted(); submits != 1 || len(*sent) != 1 || unixLines((*sent)[0]) != ownText {
		p.Errorf("sent %d times %q", submits, *sent)
	}
}

func TestOwnMessage(t *testing.T) {
	for _, program := range []pty.Process{claudeProgram, codexProgram} {
		t.Run(program.Name, func(t *testing.T) {
			p := startPrompt(t)
			p.play(program, "old text", 60)
			p.term.with(func(a *fakeagent.Agent) { a.Set("") })
			p.emptied()
			sent := p.sent()
			own := p.own()
			if left, err := own.sendOwn(ownText, fine); err != nil {
				t.Fatal(left, err)
			}
			own.close()
			p.wantOwnSent(sent, "")
		})
	}
}

// Reading the field presses no key.
func TestOwnMessageLooksWithoutKeys(t *testing.T) {
	p := startPrompt(t)
	p.onInput(func(s string) { t.Errorf("the agent got %q", s) })
	p.own().close()
	p.onInput(nil)
}

func TestInputBeforeAnOwnMessage(t *testing.T) {
	p := startPrompt(t)
	own := p.own()
	p.c.typeText(p.pane, "x") // before anything is pasted
	p.c.typeText(p.pane, "y")
	if left, err := own.sendOwn(ownText, fine); err == nil || left {
		t.Errorf("sent after all: %v, left %v", err, left)
	}
	own.close()
	p.waitText("xy")
	if pastes, submits := p.submitted(); pastes != nil || submits != 0 {
		t.Errorf("pasted %q, sent %d times", pastes, submits)
	}
}

func TestInputBehindAnOwnMessage(t *testing.T) {
	p := startPrompt(t)
	sent := p.sent()
	own := p.own()
	left, err := own.sendOwn(ownText, func() error { // right before the Enter
		p.c.typeText(p.pane, "ab")
		p.c.must(api.MethodPanePaste, api.PanePaste{Pane: p.pane, Text: "cd"}, nil)
		p.c.must(api.MethodPaneKey, api.PaneKey{Pane: p.pane, Key: api.Key{Code: api.KeyRune, Rune: 'e', Text: "e"}}, nil)
		return nil
	})
	if err != nil {
		t.Fatal(left, err)
	}
	if got := p.term.text(); strings.Contains(got, "a") {
		t.Errorf("the input overtook the message: %q", got)
	}
	own.close()
	p.wantOwnSent(sent, "abcde")
}

// More than is kept waits with its sender and is not lost either.
func TestMuchInputBehindAnOwnMessage(t *testing.T) {
	p := startPrompt(t)
	p.term.with(func(a *fakeagent.Agent) { a.Unfolded = true })
	sent := p.sent()
	own := p.own()
	done := make(chan error, 1)
	left, err := own.sendOwn(ownText, func() error {
		p.c.typeText(p.pane, "ab")
		pn := p.s.pane(p.pane)
		pn.inMu.Lock()
		own.claim.size = maxHeld // as if that much waited
		pn.inMu.Unlock()
		go func() { done <- p.c.call(api.MethodPaneInput, api.PaneInput{Pane: p.pane, Data: []byte("c")}, nil) }()
		return nil
	})
	if err != nil {
		t.Fatal(left, err)
	}
	own.close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	p.wantOwnSent(sent, "abc")
}

// Input does not wait for a claim that takes too long, and keeps its order.
func TestInputAfterAnOwnMessageGotStuck(t *testing.T) {
	p := startPrompt(t)
	own := p.own()
	if err := own.Paste("stuck"); err != nil {
		t.Fatal(err)
	}
	p.waitText("stuck")
	p.c.typeText(p.pane, "1")
	pn := p.s.pane(p.pane)
	pn.inMu.Lock()
	own.claim.until = time.Now()
	pn.inMu.Unlock()
	p.c.typeText(p.pane, "2")
	p.waitText("stuck12")
	if err := own.Keys("\r"); err == nil {
		t.Error("the Enter came behind the input")
	}
	own.close()
	p.term.with(func(a *fakeagent.Agent) {
		if a.Submits != 0 || a.Text() != "stuck12" {
			t.Errorf("sent %d times, the field holds %q", a.Submits, a.Text())
		}
	})
}

// What waited must not be sent off together with a message that stays in the field.
func TestEnterBehindAnOwnMessageThatStays(t *testing.T) {
	p := startPrompt(t)
	own := p.own()
	if err := own.Paste("stuck"); err != nil {
		t.Fatal(err)
	}
	p.waitText("stuck")
	p.c.typeText(p.pane, "1\r")
	p.c.must(api.MethodPaneKey, api.PaneKey{Pane: p.pane, Key: api.Key{Code: api.KeyEnter}}, nil)
	p.c.typeText(p.pane, "2")
	own.close()
	p.waitText("stuck12")
	if _, submits := p.submitted(); submits != 0 {
		t.Errorf("sent %d times", submits)
	}
}

func TestWithoutEnter(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "a\rb": "ab", "\r\r": "", "\x1b\r": "\x1b\r", "\x1b[13u\x1b[13;2u": "\x1b[13;2u", "\x03": "\x03",
		"a\r\x1b[200~b\rc\x1b[201~\rd": "a\x1b[200~b\rc\x1b[201~d", "\x1b[200~b\r": "\x1b[200~b\r",
	} {
		if got := string(withoutEnter([]byte(in))); got != want {
			t.Errorf("%q becomes %q, want %q", in, got, want)
		}
	}
}

// A prompt that somebody opens, writes or sends meanwhile does not fail.
func TestEditorMeetsAnOwnMessage(t *testing.T) {
	t.Run("before", func(t *testing.T) {
		p := startPrompt(t)
		own := p.own()
		defer own.close()
		p.open()
		if left, err := own.sendOwn(ownText, fine); err == nil || left {
			t.Errorf("sent after all: %v, left %v", err, left)
		}
		p.nothingSent()
	})
	for name, use := range map[string]func(c *testClient, p *promptTest, state string) error{
		"open": func(c *testClient, p *promptTest, _ string) error {
			return c.call(api.MethodPromptOpen, api.PromptOpen{Pane: p.pane}, nil)
		},
		"write": func(c *testClient, p *promptTest, state string) error {
			return c.call(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: state, Text: "mine"}, nil)
		},
		"send": func(c *testClient, p *promptTest, state string) error {
			return c.call(api.MethodPromptSend, api.PromptSend{Pane: p.pane, State: state, Text: "mine"}, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := startPrompt(t)
			sent := p.sent()
			state := p.open().State
			own := p.own()
			done := make(chan error, 1)
			if left, err := own.sendOwn(ownText, func() error {
				go func() { done <- use(p.c, p, state) }()
				return nil
			}); err != nil {
				t.Fatal(left, err)
			}
			own.close()
			if err := <-done; err != nil {
				t.Errorf("%s: %v", name, err)
			}
			want := []string{ownText}
			if name == "send" {
				want = append(want, "mine")
			}
			testutil.WaitFor(t, deadline, "the prompts", func() bool {
				p.term.agentMu.Lock()
				defer p.term.agentMu.Unlock()
				return p.term.agent.Submits == len(want)
			})
			p.submitted()
			if got := unixLines(strings.Join(*sent, "|")); got != strings.Join(want, "|") {
				t.Errorf("sent %q", got)
			}
		})
	}
}

// Without the Enter the message goes again, but only if the field shows nothing else.
func TestOwnMessageIsTakenBack(t *testing.T) {
	no := errors.New("not now")
	p := startPrompt(t)
	own := p.own()
	left, err := own.sendOwn(ownText, func() error { return no })
	own.close()
	if !errors.Is(err, no) || left || p.term.text() != "" {
		t.Errorf("%v, left %v, the field holds %q", err, left, p.term.text())
	}

	own = p.own()
	left, err = own.sendOwn(ownText, func() error {
		p.term.with(func(a *fakeagent.Agent) { a.Set(ownText + " and more") })
		p.c.waitScreen(p.pane, "and more")
		return no
	})
	own.close()
	if !errors.Is(err, no) || !left || p.term.text() != ownText+" and more" {
		t.Errorf("%v, left %v, the field holds %q", err, left, p.term.text())
	}
	if _, submits := p.submitted(); submits != 0 {
		t.Errorf("sent %d times", submits)
	}
}

func TestOwnMessageMeetsAQuestion(t *testing.T) {
	p := startPrompt(t)
	own := p.own()
	p.onInput(func(s string) {
		if strings.Contains(s, "last") {
			p.says("blocked")
		}
	})
	left, err := own.sendOwn(ownText, fine)
	own.close()
	if !errors.Is(err, errAgentBlocked) || !left {
		t.Errorf("%v, left %v", err, left)
	}
	if _, submits := p.submitted(); submits != 0 || p.term.text() != ownText {
		t.Errorf("sent %d times, the field holds %q", submits, p.term.text())
	}
}

// An agent that shows another text than it got is not sent anything.
func TestOwnMessageIsProvenFirst(t *testing.T) {
	p := startPrompt(t)
	p.term.with(func(a *fakeagent.Agent) { a.Swallow = 1 })
	own := p.own()
	left, err := own.sendOwn(ownText, fine)
	own.close()
	if !errors.Is(err, promptedit.ErrNotShown) || !left {
		t.Errorf("%v, left %v", err, left)
	}
	if _, submits := p.submitted(); submits != 0 {
		t.Errorf("sent %d times", submits)
	}
}
