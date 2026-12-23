package server

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

var geminiProgram = pty.Process{Name: "gemini", Args: []string{"gemini"}}

const manyLines = "one\ntwo\nthree\nfour"

// insert pastes text and waits until the agent has want.
func (p *promptTest) insert(text, want string) {
	p.Helper()
	p.c.must(api.MethodPromptInsert, api.PromptInsert{Pane: p.pane, Text: text}, nil)
	testutil.WaitFor(p, deadline, "the text", func() bool { return p.term.text() == want })
}

func TestPromptOfAnUnreadableFieldIsInserted(t *testing.T) {
	p := startPrompt(t)
	p.term.front(geminiProgram)
	p.term.with(func(a *fakeagent.Agent) {
		a.Unfolded = true
		a.Set("old ")
	})
	p.waitAgent("gemini")
	p.c.waitScreen(p.pane, "old")
	if got := p.open(); !got.Insert || got.Text != "" || got.State != "" {
		t.Fatalf("opened %+v", got)
	}
	p.insert(manyLines, "old "+manyLines)
	if kept := p.kept(); len(kept) != 0 {
		t.Errorf("kept %q", kept)
	}
}

func TestPromptWithAFoldedBlockTakesNewText(t *testing.T) {
	p := startPrompt(t)
	p.term.with(func(a *fakeagent.Agent) { a.Input("\x1b[200~a\nb\nc\nd\x1b[201~") })
	p.c.waitScreen(p.pane, "Pasted text")
	p.c.wantCode(api.CodePromptRefused, api.MethodPromptOpen, api.PromptOpen{Pane: p.pane})
	p.insert(" and", "[Pasted text #1 +3 lines] and")
}

func TestPromptInsertWithoutBracketedPaste(t *testing.T) {
	p := startPrompt(t)
	p.term.with(func(*fakeagent.Agent) { p.term.modes = fakeagent.PasteOff })
	testutil.WaitFor(t, deadline, "the mode", func() bool {
		pn := p.s.pane(p.pane)
		pn.mu.Lock()
		defer pn.mu.Unlock()
		return !pn.emu.Modes().BracketedPaste
	})
	for _, text := range []string{manyLines, "a\r", "a\n"} {
		err := p.c.call(api.MethodPromptInsert, api.PromptInsert{Pane: p.pane, Text: text}, nil)
		var e *proto.Error
		if !errors.As(err, &e) || !strings.Contains(e.Message, "Copy the text") {
			t.Errorf("%q: %v", text, err)
		}
	}
	p.insert("single", "single")
}

func TestPromptInsertRefused(t *testing.T) {
	p := startPrompt(t)
	text := api.PromptInsert{Pane: p.pane, Text: "new"}
	p.c.wantCode(api.CodePromptRefused, api.MethodPromptInsert,
		api.PromptInsert{Pane: p.pane, Text: strings.Repeat("x", maxPrompt+1)})
	p.term.with(func(a *fakeagent.Agent) { a.Dialog = strings.Repeat("─", 58) + "\n Esc to cancel · Enter to select" })
	p.c.waitScreen(p.pane, "Esc to cancel")
	p.c.wantCode(api.CodePromptRefused, api.MethodPromptInsert, text)
	p.term.front(shellProgram) // before the server has noticed
	p.c.wantCode(api.CodeNoAgent, api.MethodPromptInsert, text)
	p.term.with(func(a *fakeagent.Agent) {
		if a.Pastes != nil {
			t.Errorf("pasted %q", a.Pastes)
		}
	})
}

// An agent that only reports itself, here behind ssh, is one like any other.
func TestPromptOfAnAgentThatReportsItself(t *testing.T) {
	p := startPrompt(t)
	p.term.with(func(a *fakeagent.Agent) { a.Unfolded = true })
	p.term.front(shellProgram) // forgets the agent faster than another program
	p.waitAgent("")
	p.term.front(pty.Process{Name: "ssh", Args: []string{"ssh", "host"}})
	p.term.print(t, "\x1b]7501;state=idle:app=some-agent\x1b\\")
	testutil.WaitFor(t, deadline, "the report", func() bool { return p.s.pane(p.pane).agentReported() })
	if got := p.open(); !got.Insert {
		t.Fatalf("opened %+v", got)
	}
	p.insert(manyLines, manyLines)
	p.term.front(shellProgram)
	p.c.wantCode(api.CodeNoAgent, api.MethodPromptInsert, api.PromptInsert{Pane: p.pane, Text: "x"})
}
