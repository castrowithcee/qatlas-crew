// Package fakeagent plays an agent with an input field like that of Claude
// Code or Codex, for tests. It has no program and no terminal: tests pass it input and
// feed what it prints to an emulator.
package fakeagent

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/charmbracelet/x/ansi"
)

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
	// A paste beyond these is shown as a placeholder.
	maxPaste      = 800
	maxPasteLines = 2
	// PasteOn and PasteOff switch bracketed paste.
	PasteOn  = "\x1b[?2004h"
	PasteOff = "\x1b[?2004l"
)

// Agent is the state of the agent. The fields in the first part may be set
// before it is used.
type Agent struct {
	Codex    bool // the field of Codex instead of that of Claude Code
	Cols     int
	Window   int    // most rows of text in view
	Hint     string // shown in an empty field
	Footer   string // below the field, "" for the usual one
	Dialog   string // shown in place of the field
	Plain    bool   // the cursor is not drawn
	Native   bool   // the cursor is that of the terminal; Plain must be set too
	Swallow  int    // so many characters of every paste are lost
	Compose  bool   // letters with separate accents become one character
	Stubborn bool   // keys do not remove text
	Working  bool   // escape would interrupt it, see Interrupts
	Unfolded bool   // long pastes stay as text

	Submits int // how often the prompt was sent
	History int // how often an arrow key left the prompt
	// Interrupts is how often escape reached Codex at work with no list to close.
	Interrupts int
	Unknown    []string // input that a field would not expect
	Pastes     []string

	shell  bool
	text   []string // characters
	at     int      // cursor
	top    int      // first row in view
	folded int
	rest   string // input that is not complete
	// The start of the word whose list was closed with escape, plus one.
	dismissed int
}

// Set replaces the prompt and puts the cursor to its end.
func (a *Agent) Set(text string) {
	a.shell, a.text, a.at = false, nil, 0
	a.insert(text)
}

// SetCursor moves the cursor to a character.
func (a *Agent) SetCursor(at int) { a.at = min(at, len(a.text)) }

// Text returns the prompt.
func (a *Agent) Text() string {
	mark := ""
	if a.shell {
		mark = "!"
	}
	return mark + strings.Join(a.text, "")
}

// Row returns the row of the cursor.
func (a *Agent) Row() int {
	rows := a.wrap()
	return a.row(rows)
}

func (a *Agent) insert(text string) {
	if a.Compose {
		text = strings.NewReplacer("u\u0308", "ü", "o\u0308", "ö", "a\u0308", "ä").Replace(text)
	}
	if len(a.text) == 0 && strings.HasPrefix(text, "!") {
		a.shell, text = true, text[1:]
	}
	var chars []string
	for text != "" {
		c, _ := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
		chars, text = append(chars, c), text[len(c):]
	}
	a.text = slices.Insert(a.text, a.at, chars...)
	a.at += len(chars)
}

var keys = map[string]func(*Agent){
	"\x15": func(a *Agent) {
		if a.Codex {
			a.clearLine()
			return
		}
		start := a.wrap()[a.Row()].start
		if start == a.at && a.at > 0 {
			start--
		}
		a.remove(start, a.at)
	},
	"\x0b": func(a *Agent) { // to the end of the line
		end := a.at
		for end < len(a.text) && a.text[end] != "\n" {
			end++
		}
		if end == a.at && end < len(a.text) {
			end++
		}
		a.remove(a.at, end)
	},
	"\x7f": func(a *Agent) {
		if len(a.text) == 0 && !a.Stubborn {
			a.shell = false
		}
		a.remove(max(a.at-1, 0), a.at)
	},
	"\x1b[3~": func(a *Agent) { a.remove(a.at, min(a.at+1, len(a.text))) },
	"\x1b[A":  func(a *Agent) { a.vertical(-1) },
	"\x1b[B":  func(a *Agent) { a.vertical(1) },
	"\x1b[C":  func(a *Agent) { a.at = min(a.at+1, len(a.text)) },
	"\x1b": func(a *Agent) {
		switch at := a.listed(); {
		case a.Codex && at >= 0:
			a.dismissed = at + 1
		case a.Codex && a.Working:
			a.Interrupts++
		default:
			a.Unknown = append(a.Unknown, "\x1b")
		}
	},
	"\x05": func(a *Agent) {
		for a.at < len(a.text) && a.text[a.at] != "\n" {
			a.at++
		}
	},
	"\r":     func(a *Agent) { a.Submits++; a.Set("") },
	"\n":     func(a *Agent) { a.Submits++; a.Set("") }, // a field may take it so
	"\x1b[I": func(*Agent) {},                           // focus
	"\x1b[O": func(*Agent) {},
}

// Input takes bytes from the terminal.
func (a *Agent) Input(b string) {
	b, a.rest = a.rest+b, ""
	for b != "" {
		if text, ok := strings.CutPrefix(b, pasteStart); ok {
			body, after, ok := strings.Cut(text, pasteEnd)
			if !ok {
				a.rest = b
				return
			}
			a.paste(body)
			b = after
			continue
		}
		n := 1
		if strings.HasPrefix(b, "\x1b[") {
			if n = 2 + strings.IndexFunc(b[2:], func(r rune) bool { return r >= '@' && r <= '~' }) + 1; n == 2 {
				a.rest = b
				return
			}
		} else if b[0] >= ' ' && b[0] != 0x7f {
			c, _ := ansi.FirstGraphemeCluster(b, ansi.GraphemeWidth)
			a.insert(c)
			b = b[len(c):]
			continue
		}
		if fn := keys[b[:n]]; fn != nil {
			fn(a)
		} else {
			a.Unknown = append(a.Unknown, b[:n])
		}
		b = b[n:]
	}
}

func (a *Agent) paste(text string) {
	a.Pastes = append(a.Pastes, text)
	text = strings.ReplaceAll(text, "\r\n", "\n") // from ConPTY
	if a.Codex {
		a.codexPaste(text)
		return
	}
	lines := strings.Count(text, "\n")
	if !a.Unfolded && (len(utf16.Encode([]rune(text))) > maxPaste || lines > maxPasteLines) {
		a.folded++
		more := ""
		if lines > 0 {
			more = fmt.Sprintf(" +%d lines", lines)
		}
		a.insert(fmt.Sprintf("[Pasted text #%d%s]", a.folded, more))
		return
	}
	a.insert(string([]rune(text)[min(a.Swallow, len([]rune(text))):]))
}

func (a *Agent) remove(from, to int) {
	if !a.Stubborn {
		a.text = slices.Delete(a.text, from, to)
		a.at = from
	}
}

func (a *Agent) vertical(dir int) {
	if a.Codex {
		a.codexArrow(dir)
		return
	}
	rows := a.wrap()
	y := a.row(rows)
	if y+dir < 0 || y+dir >= len(rows) {
		a.History++
		if dir < 0 {
			a.Set("an older prompt")
		}
		return
	}
	a.at = below(rows, y, y+dir, a.at)
}

// below is where the cursor goes from at in row y to row to: into its column,
// or to the end of a shorter row. If a word goes on in the next row, that is
// before the last character, because the place behind belongs to the next row.
func below(rows []wrapped, y, to, at int) int {
	r := rows[to]
	end := r.end
	if to+1 < len(rows) && rows[to+1].start == end && end > r.start {
		end--
	}
	return min(r.start+at-rows[y].start, end)
}

// wrapped is a row of characters from start to end.
type wrapped struct{ start, end int }

func width(chars []string) int { return ansi.StringWidth(strings.Join(chars, "")) }

// wrap divides the prompt into rows: between words, and within a word only if
// that is longer than a row. Blanks at the start of a continued row are not
// shown.
func (a *Agent) wrap() (rows []wrapped) {
	room, fit := a.Cols-4, a.fit
	if a.Codex {
		room, fit = a.Cols-3, a.codexFit
	}
	start := 0
	for start <= len(a.text) {
		end := start
		for end < len(a.text) && a.text[end] != "\n" {
			end++
		}
		for from := start; ; {
			to := fit(from, end, room)
			rows = append(rows, wrapped{from, to})
			if to == end {
				break
			}
			for from = to; from < end && a.text[from] == " "; {
				from++
			}
			if from == end {
				if !a.Codex {
					break
				}
				from = to // it shows blanks at the end of a line
			}
		}
		if last := rows[len(rows)-1]; a.Codex && width(a.text[last.start:last.end]) == room {
			rows = append(rows, wrapped{end, end}) // for the cursor
		}
		start = end + 1
	}
	return rows
}

func (a *Agent) fit(from, end, room int) int {
	to := from
	for to < end && width(a.text[from:to+1]) <= room {
		to++
	}
	if to == end || a.text[to] == " " {
		return to
	}
	word := to
	for word > from && a.text[word-1] != " " {
		word--
	}
	stop := to
	for stop < end && a.text[stop] != " " {
		stop++
	}
	if word > from && width(a.text[word:stop]) <= room {
		return word
	}
	return to
}

func (a *Agent) row(rows []wrapped) int {
	y := 0
	for i, r := range rows {
		if r.start <= a.at {
			y = i
		}
	}
	return y
}

// Draw returns what the agent prints to show itself. Like the real one it
// jumps over blanks instead of printing them.
func (a *Agent) Draw() string {
	if a.Codex {
		return a.drawCodex()
	}
	var b strings.Builder
	b.WriteString("\x1b[?2026h\x1b[?25l\x1b[H\x1b[2J")
	line := func(s string) { b.WriteString(s + "\x1b[m\r\n") }
	line("⏺ Some output")
	line("")
	if a.Dialog != "" {
		b.WriteString(strings.ReplaceAll(a.Dialog, "\n", "\r\n"))
		return b.String() + "\x1b[?2026l"
	}
	rows := a.wrap()
	y, size := a.row(rows), min(a.Window, len(rows))
	if y < a.top || y >= a.top+size {
		a.top = y - size/2
	}
	a.top = max(min(a.top, len(rows)-size), 0)
	line(a.rule("↑", a.top))
	for i := a.top; i < a.top+size; i++ {
		mark := "  "
		if i == 0 {
			if mark = "❯\u00a0"; a.shell {
				mark = "!\u00a0"
			}
		}
		line(mark + a.drawRow(rows[i], i == y))
	}
	line(a.rule("↓", len(rows)-size-a.top))
	footer := a.Footer
	if footer == "" {
		footer = "  ? for shortcuts"
	}
	b.WriteString(strings.ReplaceAll(footer, "\n", "\r\n"))
	if a.Native {
		fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[?25h", 4+y-a.top, 3+width(a.text[rows[y].start:a.at]))
	}
	return b.String() + "\x1b[?2026l"
}

func (a *Agent) rule(arrow string, hidden int) string {
	label := ""
	if hidden > 0 {
		label = fmt.Sprintf(" %s %d more ", arrow, hidden)
	}
	return "───" + label + strings.Repeat("─", a.Cols-3-ansi.StringWidth(label))
}

func (a *Agent) drawRow(r wrapped, cursor bool) string {
	if len(a.text) == 0 && a.Hint != "" {
		return "\x1b[7m" + a.Hint[:1] + "\x1b[27m\x1b[2m" + a.Hint[1:]
	}
	var b strings.Builder
	x := 3
	for i := r.start; i < r.end; i++ {
		switch {
		case cursor && i == a.at && !a.Plain:
			fmt.Fprintf(&b, "\x1b[%dG\x1b[7m%s\x1b[27m", x, a.text[i])
		case a.text[i] != " ":
			fmt.Fprintf(&b, "\x1b[%dG%s", x, a.text[i])
		}
		x += ansi.StringWidth(a.text[i])
	}
	if cursor && a.at >= r.end && !a.Plain {
		fmt.Fprintf(&b, "\x1b[%dG\x1b[7m \x1b[27m", x)
	}
	return b.String()
}
