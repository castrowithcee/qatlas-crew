package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The agent of most tests here.
const promptAgent = "claude"

var (
	codexProgram  = pty.Process{Name: "codex", Args: []string{"codex"}}
	claudeProgram = pty.Process{Name: "claude", Args: []string{"claude"}}
	shellProgram  = pty.Process{Name: "sh", Args: []string{"-sh"}, Own: true}
)

// promptTerm is a terminal in which an agent is played.
type promptTerm struct {
	*fakeTerm
	draw chan struct{} // capacity 1

	agentMu sync.Mutex
	agent   fakeagent.Agent
	stuck   bool   // the agent does not read
	queue   string // what it has not read
	modes   string // printed before the next screen
	// onInput is called before the agent gets input.
	onInput func(string)
}

func (p *promptTerm) Write(b []byte) (int, error) {
	p.agentMu.Lock()
	hook := p.onInput
	p.agentMu.Unlock()
	if hook != nil {
		hook(string(b))
	}
	p.with(func(*fakeagent.Agent) { p.queue += string(b) })
	return len(b), nil
}

// with changes the agent and lets it draw itself.
func (p *promptTerm) with(fn func(*fakeagent.Agent)) {
	p.agentMu.Lock()
	defer p.agentMu.Unlock()
	fn(&p.agent)
	if !p.stuck {
		p.agent.Input(p.queue)
		p.queue = ""
	}
	poke(p.draw)
}

func (p *promptTerm) play() {
	for {
		select {
		case <-p.draw:
		case <-p.gone:
			return
		}
		p.agentMu.Lock()
		s := p.modes + p.agent.Draw()
		p.modes = ""
		p.agentMu.Unlock()
		select {
		case p.out <- s:
		case <-p.gone:
			return
		}
	}
}

func (p *promptTerm) text() (s string) {
	p.agentMu.Lock()
	defer p.agentMu.Unlock()
	return p.agent.Text()
}

type promptStarter struct{ made chan *promptTerm }

func (s promptStarter) Start(o pty.Options) (pty.Terminal, error) {
	p := &promptTerm{
		fakeTerm: &fakeTerm{opts: o, size: o.Size, out: make(chan string), gone: make(chan struct{})},
		draw:     make(chan struct{}, 1), agent: fakeagent.Agent{Cols: 60, Window: 8}, modes: fakeagent.PasteOn,
	}
	p.front(claudeProgram)
	go p.play()
	poke(p.draw)
	s.made <- p
	return p, nil
}

// promptTest is a server with one pane in which an agent runs.
type promptTest struct {
	*testing.T
	s      *testServer
	c      *testClient
	term   *promptTerm
	pane   state.ID
	drafts string // folder of the kept texts
}

func startPrompt(t *testing.T, change ...func(*Options)) *promptTest {
	t.Helper()
	dir, addr := t.TempDir(), testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	starter := promptStarter{make(chan *promptTerm, 1)}
	s := serveOn(t, starter, addr, l, nil, append(change, func(o *Options) { o.StateDir = dir })...)
	c, _ := s.attach(62, 30)
	p := &promptTest{T: t, s: s, c: c, pane: c.space(api.Launch{}).Pane, drafts: filepath.Join(dir, promptFolder)}
	p.term = <-starter.made
	t.Cleanup(func() {
		p.term.agentMu.Lock()
		defer p.term.agentMu.Unlock()
		if a := &p.term.agent; a.Submits+a.History+len(a.Unknown) != 0 {
			t.Errorf("%d times sent, %d times in the history, unknown input %q", a.Submits, a.History, a.Unknown)
		}
	})
	p.waitAgent(promptAgent)
	return p
}

func (p *promptTest) waitAgent(want string) {
	p.Helper()
	testutil.WaitFor(p, deadline, "agent "+want, func() bool {
		agent, _ := p.s.pane(p.pane).agentRun()
		return agent == want
	})
}

func (p *promptTest) open() (got api.PromptOpened) {
	p.Helper()
	p.c.must(api.MethodPromptOpen, api.PromptOpen{Pane: p.pane}, &got)
	return got
}

func (p *promptTest) kept() map[string]string {
	p.Helper()
	texts := map[string]string{}
	files, err := os.ReadDir(p.drafts)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		p.Fatal(err)
	}
	for _, f := range files {
		path := filepath.Join(p.drafts, f.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			p.Fatal(err)
		}
		st, err := os.Stat(path)
		if err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
			p.Errorf("mode of %s: %v, %v", path, st.Mode(), err)
		}
		texts[path] = string(raw)
	}
	return texts
}

func TestPromptIsEditedInPlace(t *testing.T) {
	p := startPrompt(t)
	raw, err := os.ReadFile(filepath.Join("..", "promptedit", "testdata", "prompt.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	p.term.with(func(a *fakeagent.Agent) { a.Set("old\n  text") })
	p.c.waitScreen(p.pane, "old")
	opened := p.open()
	if opened.Text != "old\n  text" || opened.Unsure != 0 {
		t.Fatalf("opened %+v", opened)
	}
	var res api.PromptWritten
	p.c.must(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: text}, &res)
	if res.Unchanged || p.term.text() != text {
		t.Fatalf("%+v, the agent has\n%q\nwant\n%q", res, p.term.text(), text)
	}
	again := p.open()
	if again.Text != text || again.Unsure != 0 {
		t.Errorf("opened again\n%q\nwant\n%q", again.Text, text)
	}
	p.term.with(func(a *fakeagent.Agent) { a.Pastes = nil })
	p.c.must(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: again.State, Text: text}, &res)
	p.term.with(func(a *fakeagent.Agent) {
		if !res.Unchanged || a.Pastes != nil {
			t.Errorf("unchanged text was sent: %+v, %q", res, a.Pastes)
		}
	})
	if kept := p.kept(); len(kept) != 0 {
		t.Errorf("kept after the success: %q", kept)
	}
	p.s.log.lacks(t, "Größe", "old")
}

func TestPromptOfCodex(t *testing.T) {
	p := startPrompt(t)
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	lines[20] += " in $HOME"
	text := strings.Join(lines, "\n")
	p.term.front(codexProgram)
	p.term.with(func(a *fakeagent.Agent) {
		a.Codex = true
		a.Set("old text")
	})
	p.waitAgent("codex")
	p.c.waitScreen(p.pane, "old text")
	opened := p.open()
	var res api.PromptWritten
	p.c.must(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: text}, &res)
	if res.Unchanged || p.term.text() != text {
		t.Fatalf("%+v, the agent has\n%q", res, p.term.text())
	}
	if again := p.open(); again.Text != text {
		t.Errorf("opened again %q", again.Text)
	}
}

// A block opens in full if its text was pasted through the server.
func TestPromptHoldsAPastedText(t *testing.T) {
	p := startPrompt(t)
	text := "alpha\nbeta\ngamma\ndelta"
	p.c.must(api.MethodPanePaste, api.PanePaste{Pane: p.pane, Text: text}, nil)
	p.c.waitScreen(p.pane, "[Pasted text")
	opened := p.open()
	if opened.Text != text {
		t.Fatalf("opened %q", opened.Text)
	}
	var res api.PromptWritten
	p.c.must(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: text + "!"}, &res)
	if res.Unchanged || p.term.text() != text+"!" {
		t.Fatalf("%+v, the agent has %q", res, p.term.text())
	}
}

// Escape would interrupt Codex at work, so a list it does not draw stays.
func TestPromptOfCodexAtWork(t *testing.T) {
	p := startPrompt(t)
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	text := strings.Join(lines, "\n") + " in $HOME"
	p.term.front(codexProgram)
	p.term.with(func(a *fakeagent.Agent) {
		a.Codex, a.Working = true, true
		a.Set(text)
	})
	p.waitAgent("codex")
	p.c.waitScreen(p.pane, "in $HOME")
	err := p.c.call(api.MethodPromptOpen, api.PromptOpen{Pane: p.pane}, nil)
	var e *proto.Error
	if !errors.As(err, &e) || !strings.Contains(e.Message, "while the agent works") {
		t.Errorf("error %v", err)
	}
	p.term.with(func(a *fakeagent.Agent) {
		if a.Interrupts != 0 || a.Text() != text {
			t.Errorf("%d times interrupted, the agent has %q", a.Interrupts, a.Text())
		}
	})
}

func TestPromptNeedsAnAgent(t *testing.T) {
	p := startPrompt(t)
	p.term.with(func(a *fakeagent.Agent) {
		a.Dialog = " Do you want to proceed?\n ❯ 1. Yes\n   2. No\n\n Esc to cancel · Tab to amend"
	})
	p.c.waitScreen(p.pane, "proceed")
	p.c.wantCode(api.CodePromptRefused, api.MethodPromptOpen, api.PromptOpen{Pane: p.pane})
	p.c.wantCode(api.CodeNotFound, api.MethodPromptOpen, api.PromptOpen{Pane: "nothing"})
	p.c.wantCode(api.CodeInvalid, api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: "x", Text: "x"})
	p.term.front(shellProgram) // before the server has noticed
	p.c.wantCode(api.CodeNoAgent, api.MethodPromptOpen, api.PromptOpen{Pane: p.pane})
	p.term.with(func(a *fakeagent.Agent) { a.Dialog = "$ " })
	p.waitAgent("")
	p.c.wantCode(api.CodeNoAgent, api.MethodPromptOpen, api.PromptOpen{Pane: p.pane})
}

// failure is a reason why a prompt cannot be written.
type failure struct {
	text   string // if not the usual one
	before func(p *promptTest)
	code   string
	says   string
}

// A window beside the pane makes that narrower, so that the prompt wraps elsewhere.
func TestPromptIsWrittenAtAnotherWidth(t *testing.T) {
	p := startPrompt(t)
	old := strings.TrimSpace(strings.Repeat("several words ", 9))
	p.term.with(func(a *fakeagent.Agent) { a.Set(old) })
	p.c.waitScreen(p.pane, "several words")
	opened := p.open()
	if opened.Text != old {
		t.Fatalf("read %q", opened.Text)
	}
	p.term.with(func(a *fakeagent.Agent) { a.Cols = 30 })
	p.c.waitScreen(p.pane, "\n"+strings.Repeat("─", 30)+" ")
	p.c.must(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: "new"}, nil)
	if got := p.term.text(); got != "new" {
		t.Errorf("the field holds %q", got)
	}

	opened = p.open()
	p.term.with(func(a *fakeagent.Agent) { a.Set("other"); a.Cols = 60 })
	p.c.waitScreen(p.pane, "other")
	if err := p.c.call(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: "x"}, nil); err == nil {
		t.Error("a changed field was written")
	}
}

// play lets the agent of program hold text in a field with that many columns.
func (p *promptTest) play(program pty.Process, text string, columns int) {
	p.Helper()
	p.term.front(program)
	p.term.with(func(a *fakeagent.Agent) {
		a.Codex, a.Cols = program.Name == "codex", columns
		a.Set(text)
	})
	p.waitAgent(program.Name)
	p.c.waitScreen(p.pane, text[len(text)-3:])
	p.c.waitScreen(p.pane, "\n"+strings.Repeat("─", columns)+" ")
}

// The screen does not tell a line break of the user at the edge from one of the agent, but at another width it does.
func TestPromptWithLineBreaksIsWrittenAtAnotherWidth(t *testing.T) {
	const (
		wide     = "several words several words several words several words\nand another line" // breaks at the edge of 60 columns
		narrow   = "several words severals\nwords and more of these words"                     // of 30 columns
		sentence = "several words several words several words several words and another line"
	)
	long := strings.Repeat("x", 130)
	for name, tc := range map[string]struct {
		text, changed string // changed if the field holds that later
		from, to      int
	}{
		"narrower":                {text: wide, from: 60, to: 40},
		"wider":                   {text: narrow, from: 30, to: 60},
		"without a break":         {text: sentence, from: 60, to: 30},
		"without a break, wider":  {text: sentence, from: 30, to: 60},
		"divided word":            {text: long, from: 60, to: 30},
		"divided word, wider":     {text: long + "\nend", from: 30, to: 60},
		"shell command":           {text: "!" + wide, from: 60, to: 30},
		"changed word":            {text: wide, changed: strings.Replace(wide, "line", "lime", 1), from: 60, to: 30},
		"changed word, wider":     {text: narrow, changed: strings.Replace(narrow, "more", "mode", 1), from: 30, to: 60},
		"added word":              {text: wide, changed: wide + " x", from: 60, to: 30},
		"added word at the break": {text: narrow, changed: strings.Replace(narrow, "\n", " x\n", 1), from: 30, to: 60},
		"joined at the break":     {text: narrow, changed: strings.Replace(narrow, "\n", "", 1), from: 30, to: 60},
		"divided where it wraps":  {text: "several words severalswords", changed: "several words severals words", from: 60, to: 30},
		"break elsewhere":         {text: narrow, changed: "several words severals words\nand more of these words", from: 30, to: 60},
	} {
		for _, program := range []pty.Process{claudeProgram, codexProgram} {
			t.Run(program.Name+" "+name, func(t *testing.T) {
				t.Parallel()
				p := startPrompt(t)
				p.play(program, tc.text, tc.from)
				opened := p.open()
				p.term.with(func(a *fakeagent.Agent) {
					a.Cols = tc.to
					if tc.changed != "" {
						a.Set(tc.changed)
					}
				})
				held := p.term.text()
				p.c.waitScreen(p.pane, "\n"+strings.Repeat("─", tc.to)+" ")
				err := p.c.call(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: "new"}, nil)
				if tc.changed == "" {
					if err != nil || p.term.text() != "new" {
						t.Errorf("error %v, the field holds %q", err, p.term.text())
					}
					return
				}
				if err == nil || !strings.Contains(err.Error(), "changed") || p.term.text() != held || len(p.kept()) != 1 {
					t.Errorf("error %v, the field holds %q, kept %q", err, p.term.text(), p.kept())
				}
			})
		}
	}
}

func failures() map[string]failure {
	return map[string]failure{
		"field has changed": {code: api.CodePromptRefused, says: "changed", before: func(p *promptTest) {
			p.c.typeText(p.pane, "x")
			p.c.waitScreen(p.pane, "oldx")
		}},
		"paste is off": {code: api.CodePromptRefused, says: "pasted text", before: func(p *promptTest) {
			p.term.with(func(*fakeagent.Agent) { p.term.modes = fakeagent.PasteOff })
			testutil.WaitFor(p, deadline, "the mode", func() bool {
				t := p.s.pane(p.pane)
				t.mu.Lock()
				defer t.mu.Unlock()
				return !t.emu.Modes().BracketedPaste
			})
		}},
		"agent asks": {code: api.CodePromptRefused, says: "answer", before: func(p *promptTest) {
			p.term.with(func(a *fakeagent.Agent) { a.Dialog = strings.Repeat("─", 58) + "\n Esc to cancel · Enter to select" })
			p.c.waitScreen(p.pane, "Esc to cancel")
		}},
		"agent is gone": {code: api.CodeNoAgent, says: "no agent", before: func(p *promptTest) {
			p.term.front(shellProgram)
		}},
		"another run of the agent": {code: api.CodePromptRefused, says: "changed", before: func(p *promptTest) {
			p.term.front(shellProgram)
			p.waitAgent("")
			p.term.front(claudeProgram)
			p.term.with(func(*fakeagent.Agent) {}) // prints something
			p.waitAgent(promptAgent)
		}},
		"pane is closed": {code: api.CodeNotFound, says: "not found", before: func(p *promptTest) {
			p.c.must(api.MethodPaneClose, api.Target{ID: p.pane}, nil)
		}},
		"text arrives incomplete": {code: api.CodePromptRefused, says: "does not show", before: func(p *promptTest) {
			p.term.with(func(a *fakeagent.Agent) { a.Swallow = 2 })
		}},
		"program ends meanwhile": {code: api.CodePaneEnded, says: "ended", before: func(p *promptTest) {
			p.term.with(func(*fakeagent.Agent) { p.term.stuck = true })
			go func() {
				testutil.Wait(deadline, func() bool {
					p.term.agentMu.Lock()
					defer p.term.agentMu.Unlock()
					return p.term.queue != ""
				})
				p.term.exit(pty.Result{})
			}()
		}},
		"too long": {code: api.CodePromptRefused, says: "too long", text: strings.Repeat("x", maxPrompt+1)},
		"no input for others": {code: api.CodePaneBusy, says: "being edited", before: func(p *promptTest) {
			if _, err := p.s.pane(p.pane).takeClaim(); err != nil {
				p.Fatal(err)
			}
		}},
	}
}

func TestFailureKeepsTheText(t *testing.T) {
	const text = "new text\nin two lines"
	for name, tc := range failures() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := startPrompt(t)
			p.term.with(func(a *fakeagent.Agent) { a.Set("old") })
			p.c.waitScreen(p.pane, "old")
			opened := p.open()
			if tc.before != nil {
				tc.before(p)
			}
			want := text
			if tc.text != "" {
				want = tc.text
			}
			err := p.c.call(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: want}, nil)
			var e *proto.Error
			if !errors.As(err, &e) || e.Code != tc.code || !strings.Contains(e.Message, tc.says) {
				t.Fatalf("error %v, want %s with %q", err, tc.code, tc.says)
			}
			kept := p.kept()
			for file, got := range kept {
				if got != want || !strings.HasSuffix(e.Message, file) || !filepath.IsAbs(file) {
					t.Errorf("kept %d bytes in %s, the message is %q", len(got), file, e.Message)
				}
			}
			if len(kept) != 1 {
				t.Errorf("%d texts are kept", len(kept))
			}
			p.s.log.lacks(t, "new text")
		})
	}
}

func TestKeptTextsAreNeverRemoved(t *testing.T) {
	p := startPrompt(t)
	if err := os.MkdirAll(p.drafts, 0o700); err != nil {
		t.Fatal(err)
	}
	for range maxPrompts {
		if _, err := p.s.keepPrompt("lost before"); err != nil {
			t.Fatal(err)
		}
	}
	opened := p.open()
	err := p.c.call(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: "new"}, nil)
	if err == nil || !strings.Contains(err.Error(), p.drafts) || p.term.text() != "" {
		t.Errorf("error %v, the agent has %q", err, p.term.text())
	}
	if n := len(p.kept()); n != maxPrompts {
		t.Errorf("%d texts are left", n)
	}
}

func TestNoOtherInputWhileAPromptIsWritten(t *testing.T) {
	p := startPrompt(t)
	opened := p.open()
	p.term.with(func(*fakeagent.Agent) { p.term.stuck = true })
	other, script := p.c, p.s.connect()
	writer := p.s.connect()
	written := make(chan error, 1)
	go func() {
		written <- writer.call(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: "new"}, nil)
	}()
	queued := func() (s string) {
		p.term.agentMu.Lock()
		defer p.term.agentMu.Unlock()
		return p.term.queue
	}
	// The keys of the writer come in several parts, its text is the last.
	testutil.WaitFor(t, deadline, "the text of the writer", func() bool { return strings.HasSuffix(queued(), "new\x1b[201~") })
	before := queued()
	for _, c := range []*testClient{other, script} {
		c.wantCode(api.CodePaneBusy, api.MethodPaneInput, api.PaneInput{Pane: p.pane, Data: []byte("\r")})
		c.wantCode(api.CodePaneBusy, api.MethodPaneKey, api.PaneKey{Pane: p.pane, Key: api.Key{Code: api.KeyRune, Rune: 'a'}})
		c.wantCode(api.CodePaneBusy, api.MethodPanePaste, api.PanePaste{Pane: p.pane, Text: "a"})
		c.wantCode(api.CodePaneBusy, api.MethodPromptOpen, api.PromptOpen{Pane: p.pane})
	}
	if queued() != before {
		t.Errorf("other input came through: %q", queued())
	}
	p.term.with(func(*fakeagent.Agent) { p.term.stuck = false })
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	other.typeText(p.pane, "!")
	testutil.WaitFor(t, deadline, "input after the claim", func() bool { return p.term.text() == "new!" })
}

func TestMouseIsHeldOffToo(t *testing.T) {
	p := startPrompt(t)
	p.term.with(func(*fakeagent.Agent) { p.term.modes = "\x1b[?1000h\x1b[?1006h" })
	pn := p.s.pane(p.pane)
	testutil.WaitFor(t, deadline, "the mouse mode", func() bool {
		pn.mu.Lock()
		defer pn.mu.Unlock()
		return pn.emu.Modes().Mouse
	})
	c, err := pn.takeClaim()
	if err != nil {
		t.Fatal(err)
	}
	click := api.PaneMouse{Pane: p.pane, Action: api.MousePress, Button: api.ButtonLeft, Col: 1, Row: 1}
	p.c.wantCode(api.CodePaneBusy, api.MethodPaneMouse, click)
	// The claim ends by itself.
	pn.inMu.Lock()
	c.until = time.Now()
	pn.inMu.Unlock()
	p.c.typeText(p.pane, "x")
	testutil.WaitFor(t, deadline, "input after the end of the claim", func() bool { return p.term.text() == "x" })
	late := &promptPane{p: pn, claim: c, gone: make(chan struct{})}
	if err := late.Keys("y"); !errors.Is(err, errPromptTime) {
		t.Errorf("keys after the end of the claim: %v", err)
	}
}

func TestClaimEndsWithItsClient(t *testing.T) {
	p := startPrompt(t)
	opened := p.open()
	p.term.with(func(*fakeagent.Agent) { p.term.stuck = true })
	writer := p.s.connect()
	go func() {
		_ = writer.call(api.MethodPromptWrite, api.PromptWrite{Pane: p.pane, State: opened.State, Text: "new"}, nil)
	}()
	pn := p.s.pane(p.pane)
	claimed := func() bool {
		pn.inMu.Lock()
		defer pn.inMu.Unlock()
		return pn.claim.valid()
	}
	testutil.WaitFor(t, deadline, "the claim", func() bool { return claimed() && len(p.kept()) == 1 })
	writer.conn.Close()
	testutil.WaitFor(t, deadline, "the end of the claim", func() bool { return !claimed() })
	p.c.typeText(p.pane, "x")
	if len(p.kept()) != 1 {
		t.Error("the text is not kept")
	}
}
