package promptedit

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
)

func codexPane(t *testing.T, window int, text string) *testPane {
	t.Helper()
	p := newTestPane(t, &fakeagent.Agent{Codex: true, Cols: 60, Window: window})
	p.agent.Set(text)
	p.draw()
	return p
}

func numbered(n int) string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	return strings.Join(lines, "\n")
}

func TestCodexTextComesBackUnchanged(t *testing.T) {
	for name, text := range map[string]string{
		"100 lines":        numbered(100),
		"words and breaks": strings.Repeat("a well-known path/to/it, is that so? 日本語テキスト and 👍 ", 25) + "end",
		"rows that repeat": strings.TrimSuffix(strings.Repeat("this\nand that\n", 25), "\n"),
		"equal in view":    "first\n" + strings.Repeat("same\n", 5) + numbered(20),
		"lists open":       "$one\n" + strings.ReplaceAll(numbered(20), "\n", " $HOME @x\n") + "\nx $two",
		"list at the end":  numbered(20) + "\nthe end $z",
		"shell":            "!make test\n" + numbered(20),
		"nothing":          "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := codexPane(t, 8, "old text\nwith a second line")
			if err := Write(p, p.read(""), text); err != nil {
				t.Fatalf("writing: %v\n%s", err, p.agent.Text())
			}
			if p.agent.Text() != text {
				t.Errorf("the agent has\n%q\nwant\n%q", p.agent.Text(), text)
			}
			row := p.agent.Row()
			if got := p.read(text); got.Text != text {
				t.Errorf("read again\n%q", got.Text)
			}
			if p.agent.Row() != row {
				t.Errorf("the cursor went from row %d to %d", row, p.agent.Row())
			}
			p.unharmed()
		})
	}
}

// Without the text written before, everything comes from the screen.
func TestCodexReadsTypedText(t *testing.T) {
	text := numbered(30) + "\n" + strings.Repeat("a long well-known sentence that gets wrapped ", 10) + "end"
	for _, window := range []int{2, 9} {
		for _, at := range []int{0, 100, 1 << 20} {
			t.Run(fmt.Sprintf("window %d, cursor at %d", window, at), func(t *testing.T) {
				t.Parallel()
				p := codexPane(t, window, text)
				p.lag = 5 * time.Millisecond
				p.agent.SetCursor(at)
				p.draw()
				row := p.agent.Row()
				if got := p.read("something else"); got.Text != text || got.Unsure == 0 {
					t.Errorf("got %d unsure\n%q", got.Unsure, got.Text)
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

func TestCodexRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		window int
		text   string
		want   error
	}{
		"equal rows":    {8, "start\n" + strings.Repeat("same\n", 20) + "end", ErrAmbiguous},
		"one row":       {1, "one\ntwo", ErrSmall},
		"folded":        {8, "[Pasted Content 1001 chars]", ErrFolded},
		"folded on top": {4, "[Image #1]\n" + numbered(20), ErrFolded},
		"open list":     {8, "look at @x", ErrMenu},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := codexPane(t, tc.window, tc.text)
			if _, err := Read(p, Codex, ""); err != tc.want {
				t.Errorf("error %v, want %v", err, tc.want)
			}
			if p.agent.Text() != tc.text {
				t.Errorf("the agent has %q", p.agent.Text())
			}
			p.unharmed()
		})
	}
}

// Escape interrupts an agent at work, however slowly it takes its keys.
func TestCodexAtWorkIsNotInterrupted(t *testing.T) {
	for name, tc := range map[string]struct {
		closed bool // the list was closed before
		lag    time.Duration
		want   error
	}{
		// The cursor stands in a name, and no key shows an effect for so long
		// that a list could be taking it.
		"slow":              {closed: true, lag: ignored + 100*time.Millisecond},
		"list out of sight": {want: ErrBusy},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := numbered(12) + " $x"
			p := codexPane(t, 8, text)
			if tc.closed {
				p.agent.Input(keyEscape)
			}
			p.agent.Working, p.lag = true, tc.lag
			if _, err := Read(p, Codex, ""); err != tc.want {
				t.Errorf("error %v, want %v", err, tc.want)
			}
			p.work()
			if p.agent.Interrupts != 0 || p.agent.Text() != text {
				t.Errorf("%d times interrupted, the agent has %q", p.agent.Interrupts, p.agent.Text())
			}
			p.unharmed()
		})
	}
}

// The files are recorded from Codex, with the lines of its field only.
func TestCodexRecordedScreens(t *testing.T) {
	for name, want := range map[string]struct {
		text         string
		above, below int
		menu         bool
	}{
		"codex_empty":    {},
		"codex_plain":    {text: "one\ntwo"},
		"codex_scrolled": {text: "row 18\nrow 19\nrow 20\nrow 21\nrow 22\nrow 23\nrow 24\nrow 25", above: 1, below: 1},
		"codex_folded":   {text: "[Pasted Content 1001 chars]"},
		"codex_shell":    {text: "echo hi"},
		"codex_list":     {text: "ask $example", menu: true},
	} {
		t.Run(name, func(t *testing.T) {
			f, err := parse(recorded(t, name), Codex)
			if err != nil {
				t.Fatal(err)
			}
			if text, _ := unwrap(f.rows, f.columns); text != want.text || f.above != want.above ||
				f.below != want.below || f.menu != want.menu {
				t.Errorf("%q, %d above, %d below, menu %v, want %+v", text, f.above, f.below, f.menu, want)
			}
			if f.folded() != (name == "codex_folded") || (f.mark == shellMark) != (name == "codex_shell") {
				t.Errorf("folded %v, mark %q", f.folded(), f.mark)
			}
		})
	}
}

// A line break that looked like a wrapped line may stand below a full row at another width.
func TestCodexBreakBelowAFullRow(t *testing.T) {
	asCodex := func(lines ...string) []row {
		rows := rowsOf(t, lines...)
		for i := range rows {
			rows[i].codex, rows[i].fragment = true, rows[i].head
		}
		return rows
	}
	was := pattern(asCodex("aaaa bbbbb aaaa bbbb", "cc"), 21)
	for _, tc := range []struct {
		rows []string
		want bool
	}{
		{[]string{"aaaa bbbbb", "aaaa bbbb", "cc"}, true},
		{[]string{"aaaa bbbbb", "", "aaaa bbbb", "cc"}, false},
	} {
		if got := matches(asCodex(tc.rows...), was, 10); got != tc.want {
			t.Errorf("%q: %v", tc.rows, got)
		}
	}
	was = pattern(asCodex("aaaa bbbbb", "cc"), 12)
	for _, rows := range [][]string{{"aaaa bbbbb", "", "cc"}, {"aaaa bbbbb", "cc"}} {
		if !matches(asCodex(rows...), was, 10) {
			t.Errorf("%q is refused", rows)
		}
	}
}

// Codex may continue a row in the next one after some characters.
func TestCodexMatchesAtAnotherWidth(t *testing.T) {
	t.Parallel()
	for text, changed := range map[string]string{
		"is it so?maybe":        "is it so?maybes",
		"some text日本":           "some text日",
		"some well-known thing": "some wellknown thing",
		"plain words here":      "plainwords here",
	} {
		read := func(text string, cols int) field {
			p := newTestPane(t, &fakeagent.Agent{Codex: true, Cols: cols, Window: 9})
			p.agent.Set("a few more words before " + text)
			p.draw()
			s, err := p.Screen()
			if err != nil {
				t.Fatal(err)
			}
			f, err := parse(s, Codex)
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
		for cols := 20; cols < 45; cols++ {
			for to := 20; to < 45; to += 3 {
				old, now, other := read(text, cols), read(text, to), read(changed, to)
				if was := pattern(old.rows, old.columns); !matches(now.rows, was, now.columns) || matches(other.rows, was, other.columns) {
					t.Errorf("%q in %d columns is %q, then %d", text, cols, was, to)
				}
			}
		}
	}
}
