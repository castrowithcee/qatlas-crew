package look

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

// Unkeyed blanks the keys before the labels in the status line of an editor or a text view of the kit, which is
// the last one. Widths stay, so the targets stay too. A button that is only its key goes with its target.
func Unkeyed(view string, targets []tui.Target) (string, []tui.Target) {
	at := strings.LastIndexByte(view, '\n') + 1
	line, last := view[at:], strings.Count(view, "\n")
	var out []tui.Target
	for _, t := range targets {
		if t.Rect.Y != last || t.Action == "" || t.Item != "" {
			out = append(out, t)
			continue
		}
		words := strings.Fields(ansi.Strip(ansi.Cut(line, t.Rect.X, t.Rect.X+t.Rect.Width)))
		words = slices.DeleteFunc(words, func(w string) bool { return w == "[" || w == "[!" || w == "]" || w == ">" })
		if len(words) == 0 {
			out = append(out, t)
			continue
		}
		cell := ansi.Strip(ansi.Cut(line, t.Rect.X, t.Rect.X+t.Rect.Width))
		from := t.Rect.X + ansi.StringWidth(cell[:strings.Index(cell, words[0])])
		line = blankCells(line, from, from+ansi.StringWidth(words[0]))
		if len(words) > 1 {
			out = append(out, t)
		}
	}
	return view[:at] + line, out
}

// blankCells puts spaces into the cells from to to of a line and keeps its styles.
func blankCells(line string, from, to int) string {
	var out strings.Builder
	var state byte
	for x := 0; len(line) > 0; {
		seq, width, n, next := ansi.DecodeSequence(line, state, nil)
		if width > 0 && x >= from && x < to {
			out.WriteString(strings.Repeat(" ", width))
		} else {
			out.WriteString(seq)
		}
		x += width
		line, state = line[n:], next
	}
	return out.String()
}
