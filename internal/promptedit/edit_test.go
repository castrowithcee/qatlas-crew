package promptedit

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// testPane connects the played agent with an emulator.
type testPane struct {
	t      *testing.T
	agent  *fakeagent.Agent
	emu    *vt.Emulator
	lag    time.Duration // before the agent takes input
	queue  string
	due    time.Time
	onWait func()
	fail   func(sent int) error // called before input is sent
	sent   int
	pasted []string
}

func newTestPane(t *testing.T, a *fakeagent.Agent) *testPane {
	t.Helper()
	if a.Cols == 0 {
		a.Cols, a.Window = 60, 8
	}
	emu, err := vt.New(uint16(a.Cols), 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(emu.Close)
	p := &testPane{t: t, agent: a, emu: emu}
	emu.Write([]byte(fakeagent.PasteOn))
	p.draw()
	return p
}

func (p *testPane) draw() { p.emu.Write([]byte(p.agent.Draw())) }

func (p *testPane) Pasted() []string { return p.pasted }

func (p *testPane) Idle() bool { return !p.agent.Working }

func (p *testPane) Screen() (vt.Screen, error) { return p.emu.Screen() }

func (p *testPane) Keys(s string) error {
	if strings.ContainsAny(s, "\r\n") {
		p.t.Errorf("a line break among the keys: %q", s)
	}
	return p.send(s)
}

func (p *testPane) Paste(s string) error {
	if !p.emu.Modes().BracketedPaste {
		return ErrNoPaste
	}
	b, err := p.emu.EncodePaste(s, vt.TargetUnix)
	if err != nil {
		return err
	}
	return p.send(string(b))
}

func (p *testPane) send(s string) error {
	if p.fail != nil {
		if err := p.fail(p.sent); err != nil {
			return err
		}
	}
	p.sent++
	p.queue += s
	p.due = time.Now().Add(p.lag)
	if p.lag == 0 {
		p.work()
	}
	return nil
}

func (p *testPane) work() {
	p.agent.Input(p.queue)
	p.queue = ""
	p.draw()
}

func (p *testPane) Wait(d time.Duration) error {
	<-time.After(d / 4)
	if p.queue != "" && time.Now().After(p.due) {
		p.work()
	}
	if p.onWait != nil {
		p.onWait()
	}
	return nil
}

func (p *testPane) unharmed() {
	p.t.Helper()
	if a := p.agent; a.Submits != 0 || a.History != 0 || len(a.Unknown) != 0 {
		p.t.Errorf("%d times sent, %d times in the history, unknown input %q", a.Submits, a.History, a.Unknown)
	}
}

func (p *testPane) kind() Kind {
	if p.agent.Codex {
		return Codex
	}
	return Claude
}

func (p *testPane) read(last string) Prompt {
	p.t.Helper()
	got, err := Read(p, p.kind(), last)
	if err != nil {
		p.t.Fatalf("reading: %v", err)
	}
	return got
}

func examplePrompt(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/prompt.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTextComesBackUnchanged(t *testing.T) {
	long := ""
	for i := range 120 {
		long += fmt.Sprintf("Zeile %d mit etwas Text äöü 👍\n", i)
	}
	for name, text := range map[string]string{
		"example": examplePrompt(t), "many lines": long, "one long line": strings.Repeat("wörter und 👩\u200d👩\u200d👧 ", 90) + "ende",
		"shell": "!make test", "nothing": "", "break at the end": "a\n", "blank rows": "\n\nx",
		"accents": "u\u0308ber\nA\u0301",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newTestPane(t, &fakeagent.Agent{Hint: "Try something"})
			p.agent.Set("old text\nwith a second line")
			p.agent.SetCursor(4)
			p.draw()
			if err := Write(p, p.read(""), text); err != nil {
				t.Fatalf("writing: %v\n%s", err, p.agent.Text())
			}
			if p.agent.Text() != text {
				t.Errorf("the agent has\n%q\nwant\n%q", p.agent.Text(), text)
			}
			row := p.agent.Row()
			if got := p.read(text); got.Text != text || got.Unsure != 0 {
				t.Errorf("read again\n%q\nwant\n%q", got.Text, text)
			}
			if p.agent.Row() != row {
				t.Errorf("the cursor went from row %d to %d", row, p.agent.Row())
			}
			for _, part := range p.agent.Pastes {
				if strings.Contains(part, "\x1b") {
					t.Errorf("escape in %q", part)
				}
			}
			p.unharmed()
		})
	}
}

// The last row of the text is a little shorter than the field, fills it or has
// just begun.
func TestTextAroundAFullRow(t *testing.T) {
	const columns = 60
	for _, codex := range []bool{false, true} {
		room := columns - 4
		if codex {
			room = columns - 3
		}
		full := func(prefix string) string { return prefix + distinct("w", room-len(prefix)) }
		long := distinct("x", 300)
		for name, tc := range map[string]struct {
			window int
			start  string
		}{
			"all in view": {20, ""}, "after a full line": {20, full("a ") + "\n"},
			"hidden rows": {4, long + "\n"}, "hidden rows and prefix": {4, "new " + long + "\n"},
		} {
			for _, end := range []string{"", "\n", " "} {
				t.Run(fmt.Sprintf("codex %v, %s, end %q", codex, name, end), func(t *testing.T) {
					t.Parallel()
					for n := room - 2; n <= room+2; n++ {
						p := newTestPane(t, &fakeagent.Agent{Codex: codex, Cols: columns, Window: tc.window})
						writeAndRead(t, p, tc.start+distinct("y", n)+end)
					}
				})
			}
		}
	}
}

// writeAndRead writes text and expects it back, also when nothing but the
// screen tells of it, apart from what that cannot show.
func writeAndRead(t *testing.T, p *testPane, text string) {
	t.Helper()
	if err := Write(p, p.read(""), text); err != nil || p.agent.Text() != text {
		t.Fatalf("writing %q: %v\n%q", text, err, p.agent.Text())
	}
	if got := p.read(text); got.Text != text || got.Unsure != 0 {
		t.Errorf("read again %q, want %q", got.Text, text)
	}
	got := p.read("")
	same := got.Text == text
	if got.Unsure > 0 || strings.HasSuffix(text, " ") {
		same = slices.Equal(strings.Fields(got.Text), strings.Fields(text))
	}
	if !same || strings.HasSuffix(got.Text, "\n") && !strings.HasSuffix(text, "\n") && !strings.HasSuffix(text, " ") {
		t.Errorf("read from the screen %q, want %q", got.Text, text)
	}
	p.unharmed()
}

// Without the text written before, all but line breaks at the edge comes from
// the screen.
func TestReadsTypedText(t *testing.T) {
	var b strings.Builder
	for i := range 15 {
		fmt.Fprintf(&b, "%d. Größe 日本 👍🏽 im Feld\n\n    code { %d }\n", i, i)
	}
	text := b.String() + strings.Repeat("ein langer Satz der umbrochen wird ", 20) + "ende"
	for cursor, agent := range map[string]fakeagent.Agent{"drawn": {}, "hidden": {Plain: true}, "native": {Plain: true, Native: true}} {
		for _, at := range []int{0, 200, 1 << 20} {
			t.Run(fmt.Sprintf("%s cursor at %d", cursor, at), func(t *testing.T) {
				t.Parallel()
				agent := agent
				agent.Cols, agent.Window = 80, 15
				p := newTestPane(t, &agent)
				p.lag = 30 * time.Millisecond
				p.agent.Set(text)
				p.agent.SetCursor(at)
				p.draw()
				row := p.agent.Row()
				got := p.read("something else")
				if got.Text != text {
					t.Errorf("got\n%q\nwant\n%q", got.Text, text)
				}
				if got.Unsure == 0 {
					t.Error("the wrapped line is not marked as unsure")
				}
				p.work()
				if p.agent.Row() != row {
					t.Errorf("the cursor went from row %d to %d", row, p.agent.Row())
				}
				p.unharmed()
			})
		}
	}
}

// A slow agent must not get more arrow keys than there are rows.
func TestSlowAgentKeepsItsPrompt(t *testing.T) {
	t.Parallel()
	p := newTestPane(t, &fakeagent.Agent{})
	p.lag = 3 * quiet
	text := strings.TrimSuffix(strings.Repeat("a line\n", 30), "\n")
	p.agent.Set(text)
	p.draw()
	if got := p.read(""); got.Text != text {
		t.Errorf("got %q", got.Text)
	}
	p.work()
	p.unharmed()
}

func TestWriteFailures(t *testing.T) {
	gone := errors.New("gone")
	for name, tc := range map[string]struct {
		agent fakeagent.Agent
		text  string
		setup func(*testPane)
		want  error
	}{
		"paste is off": {text: "new", want: ErrNoPaste,
			setup: func(p *testPane) { p.emu.Write([]byte(fakeagent.PasteOff)) }},
		"characters are lost": {text: "new", agent: fakeagent.Agent{Swallow: 1}, want: ErrNotShown},
		"a line is missing": {text: "new\n\ntext", want: ErrNotShown, setup: func(p *testPane) {
			p.onWait = func() { p.agent.Set(strings.ReplaceAll(p.agent.Text(), "\n\n", "\n")); p.draw() }
		}},
		"the text is folded": {text: "new", want: ErrFolded, setup: func(p *testPane) {
			p.onWait = func() {
				if p.agent.Text() == "new" {
					p.agent.Set("[Pasted text #1 +3 lines]")
					p.draw()
				}
			}
		}},
		"the old text stays": {text: "new", agent: fakeagent.Agent{Stubborn: true}, want: ErrNotEmpty},
		"the agent asks meanwhile": {text: "new", want: ErrNoField, setup: func(p *testPane) {
			p.onWait = func() { p.agent.Dialog = " Do you want to proceed?\n ❯ 1. Yes\n"; p.draw() }
		}},
		"the agent ends between the parts": {text: "one\ntwo\nthree", want: gone, setup: func(p *testPane) {
			p.fail = func(sent int) error {
				if sent == 2 {
					return gone
				}
				return nil
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newTestPane(t, &tc.agent)
			p.agent.Set("old")
			p.draw()
			now := p.read("")
			if tc.setup != nil {
				tc.setup(p)
			}
			if err := Write(p, now, tc.text); err != tc.want {
				t.Errorf("error %v, want %v", err, tc.want)
			}
			if tc.want == ErrNoPaste && p.agent.Text() != "old" {
				t.Errorf("the old text is gone: %q", p.agent.Text())
			}
			p.unharmed()
		})
	}
}

func TestChangeIsSeen(t *testing.T) {
	t.Parallel()
	p := newTestPane(t, &fakeagent.Agent{})
	p.agent.Set("eins\nzwei")
	p.draw()
	before := p.read("")
	p.agent.Input("x")
	p.draw()
	after := p.read("eins\nzwei")
	if before.Look == after.Look || after.Text != "eins\nzweix" {
		t.Errorf("%+v and %+v", before, after)
	}
}
