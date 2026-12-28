package fakeagent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Codex has the same kind of field with another mark. It does not say how many
// rows are scrolled out, scrolls by no more than it must, wraps after some
// characters and between wide ones too, and offers a list while the cursor is
// in a "$name" or "@file". That list takes the arrow keys until escape.

// A paste beyond this is shown as a placeholder.
const maxCodexPaste = 1000

func (a *Agent) codexPaste(text string) {
	if n := len([]rune(text)); n > maxCodexPaste {
		block := fmt.Sprintf("[Pasted Content %d chars]", n)
		if same := strings.Count(a.Text(), block); same > 0 {
			block += fmt.Sprintf(" #%d", same+1)
		}
		a.insert(block)
		return
	}
	a.insert(string([]rune(text)[min(a.Swallow, len([]rune(text))):]))
}

// listed returns where the word starts that the list is about, -1 if no list
// is open.
func (a *Agent) listed() int {
	blank := func(i int) bool { return a.text[i] == " " || a.text[i] == "\n" }
	start := a.at
	for start > 0 && !blank(start-1) {
		start--
	}
	if start >= len(a.text) || a.text[start] != "$" && a.text[start] != "@" || start+1 == a.dismissed {
		return -1
	}
	return start
}

// clearLine removes from the start of the line to the cursor, at the start of
// a line the break before it.
func (a *Agent) clearLine() {
	from := a.at
	for from > 0 && a.text[from-1] != "\n" {
		from--
	}
	if from == a.at && from > 0 {
		from--
	}
	a.remove(from, a.at)
}

// codexArrow is an arrow key up or down. Past the first and the last row the
// cursor goes to the start and the end of the text, and from there into the
// history.
func (a *Agent) codexArrow(dir int) {
	if a.listed() >= 0 {
		return // it moves in the list
	}
	rows := a.wrap()
	y := a.row(rows)
	end := 0
	if dir > 0 {
		end = len(a.text)
	}
	switch {
	case y+dir >= 0 && y+dir < len(rows):
		to := rows[y+dir]
		a.at = min(to.start+a.at-rows[y].start, to.end)
	case a.at != end:
		a.at = end
	default:
		a.History++
		if dir < 0 {
			a.Set("an older prompt")
		}
	}
}

// codexFit is fit for Codex.
func (a *Agent) codexFit(from, end, room int) int {
	to := from
	for to < end && width(a.text[from:to+1]) <= room {
		to++
	}
	if to == end || a.text[to] == " " {
		return to
	}
	for at := to; at > from; at-- {
		if a.mayBreak(at) {
			return at
		}
	}
	return to
}

// mayBreak reports whether a row may end before the character at at.
func (a *Agent) mayBreak(at int) bool {
	before, after := a.text[at-1], a.text[at]
	switch {
	case before == " " || ansi.StringWidth(before) == 2 || ansi.StringWidth(after) == 2:
		return true
	case slices.Contains([]string{"?", "!", "}", "|", "—"}, before):
		return true
	case before == "-" || before == "/":
		return at > 1 && a.text[at-2] != " " && a.text[at-2] != "-" && !strings.ContainsAny(after, "0123456789")
	}
	return false
}

func (a *Agent) drawCodex() string {
	var b strings.Builder
	b.WriteString("\x1b[?2026h\x1b[?25l\x1b[H\x1b[2J")
	line := func(s string) { b.WriteString(s + "\x1b[m\r\n") }
	// Its title says whether it is at work.
	title := "project"
	if a.Working {
		title = "⠋ " + title
	}
	b.WriteString("\x1b]0;" + title + "\a")
	line("  >_ OpenAI Codex")
	line("")
	if a.Dialog != "" {
		b.WriteString(strings.ReplaceAll(a.Dialog, "\n", "\r\n"))
		return b.String() + "\x1b[?2026l"
	}
	above := 2
	rows := a.wrap()
	// The list is not drawn if the field leaves no room, but it is open.
	if a.listed() >= 0 && len(rows) <= a.Window {
		line("› example        Does something")
		line("  enter insert · esc close")
		above += 2
	}
	y, size := a.row(rows), min(a.Window, len(rows))
	a.top = max(min(a.top, y), y-size+1)
	a.top = max(min(a.top, len(rows)-size), 0)
	line("\x1b[38;2;128;128;128m" + strings.Repeat("─", a.Cols))
	for i := a.top; i < a.top+size; i++ {
		mark := "  "
		if i == a.top {
			if mark = "\x1b[1m›\x1b[m "; a.shell {
				mark = "\x1b[1m!\x1b[m "
			}
		}
		line(mark + a.drawCodexRow(rows[i]) + a.scrollMark(i, size, len(rows)))
	}
	line("\x1b[38;2;128;128;128m" + strings.Repeat("─", a.Cols))
	b.WriteString("  ? for shortcuts")
	fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[?25h", above+2+y-a.top, 3+width(a.text[rows[y].start:a.at]))
	return b.String() + "\x1b[?2026l"
}

// scrollMark is the arrow in the last column of row i of n, of which size are
// in view.
func (a *Agent) scrollMark(i, size, n int) string {
	arrow := ""
	if i == a.top && a.top > 0 {
		arrow = "↑"
	}
	if i == a.top+size-1 && i < n-1 {
		arrow = "↓" // in a window of one row it wins
	}
	if arrow == "" {
		return ""
	}
	return fmt.Sprintf("\x1b[%dG\x1b[2m%s", a.Cols, arrow)
}

func (a *Agent) drawCodexRow(r wrapped) string {
	if len(a.text) == 0 && !a.shell {
		return "\x1b[2mAsk Codex to do anything"
	}
	var b strings.Builder
	x := 3
	for i := r.start; i < r.end; i++ {
		if a.text[i] != " " {
			fmt.Fprintf(&b, "\x1b[%dG%s", x, a.text[i])
		}
		x += ansi.StringWidth(a.text[i])
	}
	return b.String()
}
