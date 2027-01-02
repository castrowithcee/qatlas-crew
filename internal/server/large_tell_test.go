package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	tellOn     = "notify-agents: true\n"
	smallFiles = "limits:\n  lines-code: 5\n  func-lines: 3\n"
)

// ending is how the work of an agent ended.
type ending struct {
	pane state.ID
	err  error
}

// tellTest is an agent in a repository with a server that may tell it about long files.
type tellTest struct {
	*promptTest
	repo, limits, cache string
	ends                chan ending
	read                *opened
}

func startTelling(t *testing.T, limits string, change ...func(*Options)) *tellTest {
	t.Helper()
	dir := t.TempDir()
	tt := &tellTest{repo: filepath.Join(dir, "a"), limits: filepath.Join(dir, "limits.yaml"), ends: make(chan ending, 20), read: &opened{}}
	before := largeHost
	t.Cleanup(func() { largeHost = before }) // runs after the server has ended
	largeHost = func(h git.Host) git.Host { return openedHost{h, tt.read} }
	gitAt(t, tt.repo, "init", "-q", "-b", "main")
	put(t, filepath.Join(tt.repo, "x.go"), shortFile(3))
	put(t, filepath.Join(tt.repo, "old.go"), shortFile(8))
	commitAll(t, tt.repo, "code")
	put(t, tt.limits, limits)
	tt.cache = t.TempDir()
	tt.promptTest = startPrompt(t, append([]func(*Options){tt.options}, change...)...)
	tt.reconnect(proto.CapLargeTell)
	tt.settle(tt.promptTest, tt.repo, 1)
	return tt
}

func (p *tellTest) options(o *Options) {
	o.CacheDir, o.LimitsFile = p.cache, p.limits
	o.TellTimes = TellTimes{Settle: 20 * time.Millisecond, Typed: time.Nanosecond,
		Done: func(id state.ID, err error) { p.ends <- ending{id, err} }}
}

// restart stops the server and starts the next one, which has the same session.
func (p *tellTest) restart() {
	p.Helper()
	p.s.stop()
	l, err := proto.Listen(p.s.addr)
	if err != nil {
		p.Fatal(err)
	}
	starter := promptStarter{make(chan *promptTerm, 1)}
	p.s = serveOn(p.T, starter, p.s.addr, l, nil, p.options, func(o *Options) { o.StateDir = filepath.Dir(p.promptTest.drafts) })
	p.term = <-starter.made
	p.c = p.s.connect(proto.CapScreenDelta, proto.CapLargeTell)
	p.c.must(api.MethodClientAttach, api.Size{Cols: 62, Rows: 30}, nil)
	p.holdsText()
	p.waitAgent(promptAgent)
	p.submitted() // the command that resumes a conversation
}

// reconnect replaces the client by one that has said that it holds no text, if it can.
func (p *tellTest) reconnect(caps ...string) {
	p.Helper()
	p.c.conn.Close()
	testutil.WaitFor(p, deadline, "the client to leave", func() bool {
		p.s.mu.Lock()
		defer p.s.mu.Unlock()
		return len(p.s.clients) == 0
	})
	p.c = p.s.connect(append(caps, proto.CapScreenDelta)...)
	p.c.must(api.MethodClientAttach, api.Size{Cols: 62, Rows: 30}, nil)
	if len(caps) > 0 {
		p.holdsText()
	}
}

func (p *tellTest) holdsText(panes ...state.ID) {
	p.Helper()
	p.c.must(api.MethodPromptDrafts, api.PromptDrafts{Client: "test", Panes: panes}, nil)
}

// settle puts the agent of p at rest into dir, as the process pid.
func (p *tellTest) settle(of *promptTest, dir string, pid int) {
	p.Helper()
	p.runsIn(of, dir, pid)
	of.says("idle")
}

func (p *tellTest) runsIn(of *promptTest, dir string, pid int) {
	p.Helper()
	of.term.setDir(dir)
	program := claudeProgram
	program.ID = pty.ProcessID{PID: pid, Start: 1}
	of.term.front(program)
	pn := p.s.pane(of.pane)
	pn.lookAtFront(of.term, time.Now(), pn.outputs.Load())
}

// another is a second agent, at rest in dir.
func (p *tellTest) another(dir string) *promptTest {
	p.Helper()
	made := p.c.space(api.Launch{})
	o := *p.promptTest
	o.pane, o.term = made.Pane, <-p.s.opts.Starter.(promptStarter).made
	o.waitAgent(promptAgent)
	p.settle(&o, dir, 2)
	return &o
}

// begin lets the agent work and returns once the stand before that is known.
func (p *tellTest) begin() {
	p.Helper()
	p.says("working")
	p.begun()
}

func (p *tellTest) begun() {
	p.Helper()
	testutil.WaitFor(p, deadline, "the stand before the work", func() bool {
		p.s.telling.mu.Lock()
		defer p.s.telling.mu.Unlock()
		for w := range p.s.telling.works {
			if w.pane.id == p.pane && w.measured {
				return true
			}
		}
		return false
	})
}

// end lets the agent rest and returns what came of its work.
func (p *tellTest) end() error {
	p.Helper()
	p.says("idle")
	return p.ended()
}

func (p *tellTest) ended() error {
	p.Helper()
	for limit := time.After(deadline); ; {
		select {
		case e := <-p.ends:
			if e.pane == p.pane { // not that of another one
				return e.err
			}
		case <-limit:
			p.Fatal("nothing came of the work")
			return nil
		}
	}
}

// work is one in which x.go gets so many lines.
func (p *tellTest) work(lines int) error {
	p.Helper()
	p.begin()
	put(p.T, filepath.Join(p.repo, "x.go"), shortFile(lines))
	return p.end()
}

func (p *tellTest) write(name, text string) { put(p.T, filepath.Join(p.repo, name), text) }

// untold checks that the work ended for that reason and that the agent got nothing.
func (p *tellTest) untold(err, want error) {
	p.Helper()
	if !errors.Is(err, want) {
		p.Errorf("the work ended with %v, want %v", err, want)
	}
	if pastes, submits := p.submitted(); pastes != nil || submits != 0 {
		p.Errorf("pasted %q, sent %d times", pastes, submits)
	}
}

// told returns the one message that the agent got.
func (p *tellTest) told(err error, sent *[]string) string {
	p.Helper()
	if err != nil {
		p.Fatalf("the work ended with %v, the field holds\n%s\n%s", err, p.term.text(), p.c.screen(p.pane))
	}
	p.waitText("")
	_, submits := p.submitted()
	if submits != 1 || len(*sent) != 1 {
		p.Fatalf("sent %d times %q", submits, *sent)
	}
	text := unixLines((*sent)[0])
	*sent = nil
	return text
}

func TestAgentIsToldWhatItMadeTooLong(t *testing.T) {
	p := startTelling(t, tellOn+smallFiles)
	sent := p.sent()
	p.begin()
	p.write("x.go", withFunction)
	p.write("grown.go", shortFile(9))
	text := p.told(p.end(), sent)
	want := tellStart + "\n- grown.go: 9 lines, 50 characters (limit 5)\n- x.go: 6 lines, 38 characters (limit 5)\n" +
		"- x.go: F: 4 lines, complexity 1 (limit 3)\n" + tellEnd
	if text != want {
		t.Errorf("sent\n%s\nwant\n%s", text, want)
	}
	e := p.c.waitEvent(api.EventLargeTold, func(api.Event) bool { return true })
	if e.Pane != p.pane || *e.Told != (api.LargeTold{Agent: "claude", Files: 2, Functions: 1}) {
		t.Errorf("told the clients %+v of %s", e.Told, e.Pane)
	}
	p.s.log.lacks(t, "grown.go", p.repo)
}

func TestAgentIsToldOnceUntilItGrows(t *testing.T) {
	p := startTelling(t, tellOn+smallFiles)
	sent := p.sent()
	if text := p.told(p.work(9), sent); !strings.Contains(text, "- x.go: 9 lines") || strings.Contains(text, "old.go") {
		t.Fatalf("sent %q", text)
	}
	p.untold(p.work(9), errNothingNew)
	p.untold(p.work(3), errNothingNew)
	p.untold(p.work(9), errNothingNew) // as long as it was told
	if text := p.told(p.work(10), sent); !strings.Contains(text, "- x.go: 10 lines") {
		t.Errorf("sent %q", text)
	}
	// What was there before counts once it grows.
	p.begin()
	p.write("old.go", shortFile(9))
	if text := p.told(p.end(), sent); !strings.Contains(text, "- old.go: 9 lines") || strings.Contains(text, "x.go") {
		t.Errorf("sent %q", text)
	}
}

// An agent that does not report its status is known by its screen and title.
func TestAgentIsToldByItsScreen(t *testing.T) {
	p := startTelling(t, tellOn+smallFiles)
	sent := p.sent()
	p.term.print(t, "\x1b]7501;state=clear:app=claude-code\x1b\\")
	title := func(text, status string) {
		p.term.print(t, "\x1b]0;"+text+"\a")
		testutil.WaitFor(t, deadline, "the agent to be "+status, func() bool { return p.s.pane(p.pane).information().AgentStatus == status })
	}
	title("✳ rest", api.AgentIdle)
	title("⠋ work", api.AgentWorking)
	p.begun()
	p.write("x.go", shortFile(9))
	title("✳ rest", api.AgentIdle)
	if text := p.told(p.ended(), sent); !strings.Contains(text, "- x.go: 9 lines") {
		t.Errorf("sent %q", text)
	}
}

// The same agent is told nothing twice by the next server either, whether its process or its conversation goes on.
func TestAgentIsToldOnceAcrossServers(t *testing.T) {
	for name, tc := range map[string]struct {
		session string
		pid     int
	}{"the same process": {"", 1}, "a resumed conversation": {"s1", 9}} {
		t.Run(name, func(t *testing.T) {
			p := startTelling(t, tellOn+smallFiles)
			report := func() {
				if tc.session != "" {
					p.c.must(api.MethodPaneReportAgent, api.PaneReportAgent{Pane: p.pane, Source: "qcrew:claude", Agent: "claude",
						SessionID: tc.session, Seq: 1, Start: "startup"}, nil)
				}
			}
			report()
			sent := p.sent()
			p.told(p.work(9), sent)
			p.restart()
			p.settle(p.promptTest, p.repo, tc.pid)
			report()
			sent = p.sent()
			p.untold(p.work(3), errNothingNew)
			p.untold(p.work(9), errNothingNew)
			if text := p.told(p.work(10), sent); !strings.Contains(text, "- x.go: 10 lines") {
				t.Errorf("sent %q", text)
			}
		})
	}
}

// A question belongs to the work, and so does a short rest.
func TestWorkGoesOnAfterAQuestion(t *testing.T) {
	p := startTelling(t, tellOn+smallFiles, func(o *Options) { o.TellTimes.Settle = time.Second })
	sent := p.sent()
	p.begin()
	p.write("x.go", shortFile(9))
	p.says("blocked")
	p.says("working")
	p.says("idle")
	p.says("working")
	if text := p.told(p.end(), sent); !strings.Contains(text, "- x.go: 9 lines") {
		t.Errorf("sent %q", text)
	}
}

func TestTellingIsOffUnlessSwitchedOn(t *testing.T) {
	project := func(p *tellTest, on string) {
		real, err := filepath.EvalSymlinks(p.repo)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(p.limits)
		if err != nil {
			t.Fatal(err)
		}
		put(t, p.limits, string(data)+"projects:\n  '"+fsys.ParsePath(real)+"':\n    notify-agents: "+on+"\n")
	}
	for name, tc := range map[string]struct{ all, project string }{
		"as it comes":                  {"", ""},
		"off for all":                  {"notify-agents: false\n", ""},
		"on for all, off for this one": {tellOn, "false"},
	} {
		t.Run(name, func(t *testing.T) {
			p := startTelling(t, tc.all+smallFiles)
			if tc.project != "" {
				project(p, tc.project)
			}
			p.says("working")
			p.write("x.go", shortFile(9))
			p.untold(p.end(), errTellOff)
			if read := p.read.take(); len(read) != 0 {
				t.Errorf("read %v", read)
			}
		})
	}
	t.Run("off for all, on for this one", func(t *testing.T) {
		p := startTelling(t, "display: false\n"+smallFiles)
		project(p, "true")
		sent := p.sent()
		p.told(p.work(9), sent)
	})
	t.Run("switched on meanwhile", func(t *testing.T) {
		p := startTelling(t, smallFiles)
		p.says("working")
		p.untold(p.ended(), errTellOff)
		put(t, p.limits, tellOn+smallFiles)
		p.write("x.go", shortFile(9))
		p.says("idle")
		p.untold(p.work(9), errNothingNew)
	})
	t.Run("switched off meanwhile", func(t *testing.T) {
		p := startTelling(t, tellOn+smallFiles)
		p.begin()
		p.write("x.go", shortFile(9))
		put(t, p.limits, smallFiles)
		p.untold(p.end(), errTellOff)
	})
}

// disturbed is why a message is kept back.
type disturbed struct {
	before func(*tellTest)
	want   error
}

func disturbances() map[string]disturbed {
	question := strings.Repeat("─", 58) + "\n Esc to cancel · Enter to select"
	set := func(text string) func(*tellTest) {
		return func(p *tellTest) {
			p.term.with(func(a *fakeagent.Agent) { a.Set(text) })
			testutil.WaitFor(p, deadline, "the field", func() bool { return p.fieldHolds(text) })
		}
	}
	return map[string]disturbed{
		"text in the field":   {set("half a tho"), promptedit.ErrHolds},
		"blanks in the field": {set("  "), promptedit.ErrHolds},
		"a shell command":     {set("!ls"), promptedit.ErrHolds},
		"a question": {func(p *tellTest) {
			p.term.with(func(a *fakeagent.Agent) { a.Dialog = question })
			p.c.waitScreen(p.pane, "Esc to cancel")
		}, errAgentBlocked},
		"no field to read": {func(p *tellTest) {
			p.term.print(p.T, reportOf("gemini", "working"))
		}, errWorkGone},
		"another program in front": {func(p *tellTest) {
			p.term.front(pty.Process{Name: "vim", Args: []string{"vim"}})
		}, errAgentNotReady},
		"text in an editor": {func(p *tellTest) { p.holdsText(p.pane) }, errDraft},
		"text in the editor of a client that is gone": {func(p *tellTest) {
			other := p.s.connect(proto.CapLargeTell)
			other.must(api.MethodClientAttach, api.Size{Cols: 62, Rows: 30}, nil)
			other.must(api.MethodPromptDrafts, api.PromptDrafts{Client: "other", Panes: []state.ID{p.pane}}, nil)
			other.conn.Close()
			testutil.WaitFor(p, deadline, "the client to leave", func() bool {
				p.s.mu.Lock()
				defer p.s.mu.Unlock()
				return len(p.s.clients) == 1
			})
		}, errDraft},
		"a client that says nothing about its editors": {func(p *tellTest) { p.s.attach(62, 30) }, errDraftUnsure},
		"a client that has not said anything yet": {func(p *tellTest) {
			p.s.connect(proto.CapLargeTell).must(api.MethodClientAttach, api.Size{Cols: 62, Rows: 30}, nil)
		}, errDraftUnsure},
		"a view that is scrolled back": {func(p *tellTest) {
			p.term.print(p.T, strings.Repeat("\r\n", 60))
			p.term.print(p.T, "")
			pn := p.s.pane(p.pane)
			_ = pn.withEmulator(func(emu *vt.Emulator) error { emu.ScrollBy(-5); return nil })
		}, errScrolled},
	}
}

// Each of these keeps the message back, and what the field holds stays as it is.
func TestAgentIsNotDisturbed(t *testing.T) {
	for name, tc := range disturbances() {
		t.Run(name, func(t *testing.T) {
			p := startTelling(t, tellOn+smallFiles)
			p.begin()
			p.write("x.go", shortFile(9))
			tc.before(p)
			held := p.term.text()
			p.untold(p.end(), tc.want)
			if got := p.term.text(); got != held {
				t.Errorf("the field holds %q, before %q", got, held)
			}
			p.begin()
			if err := p.end(); err == nil { // it is not made up for
				t.Error("told later")
			}
			p.untold(nil, nil)
		})
	}
}

// fieldHolds reports whether the screen shows more than an empty field.
func (p *tellTest) fieldHolds(text string) bool {
	pn := p.s.pane(p.pane)
	pn.mu.Lock()
	defer pn.mu.Unlock()
	s, err := pn.emu.Screen()
	return err == nil && !promptedit.Empty(s, promptedit.Claude) && promptedit.Ends(s, promptedit.Claude, text)
}

// The client comes back and says that the text is gone.
func TestTextOfAClientCountsUntilItIsBack(t *testing.T) {
	p := startTelling(t, tellOn+smallFiles)
	p.holdsText(p.pane)
	p.reconnect() // another one, which knows nothing about it
	p.untold(p.work(9), errDraftUnsure)
	p.reconnect(proto.CapLargeTell)
	sent := p.sent()
	p.told(p.work(10), sent)
}

func TestAgentIsNotToldWhileSomebodyTypes(t *testing.T) {
	p := startTelling(t, tellOn+smallFiles, func(o *Options) { o.TellTimes.Typed = time.Hour })
	p.begin()
	p.write("x.go", shortFile(9))
	p.c.typeText(p.pane, "x")
	p.c.typeText(p.pane, "\x7f")
	p.waitText("")
	p.untold(p.end(), errTyped)
}

// An agent that cannot be read never gets anything.
func TestOnlyReadableAgentsAreTold(t *testing.T) {
	p := startTelling(t, tellOn+smallFiles)
	p.term.front(pty.Process{Name: "gemini", Args: []string{"gemini"}, ID: pty.ProcessID{PID: 5, Start: 1}})
	pn := p.s.pane(p.pane)
	pn.lookAtFront(p.term, time.Now(), pn.outputs.Load())
	says := func(status string) { p.term.print(t, reportOf("gemini", status)); p.term.print(t, "") }
	says("idle")
	p.waitAgent("gemini")
	says("working")
	p.begun()
	p.write("x.go", shortFile(9))
	says("idle")
	p.untold(p.ended(), errUnreadable)
}
