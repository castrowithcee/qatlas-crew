package diffview

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// colorLines is how many lines of a hunk are colored together.
	colorLines = 100
	// colorBytes is the most text of them that gets syntax colors.
	colorBytes = 64 << 10
)

type chunk struct{ hunk, n int }

// spans are the syntax colors of a line. Only the lines around those on the
// screen are ever colored, so a comment that opened far above may be missed.
func (v *View) spans(hunk, line int) []tui.TextSpan {
	c := chunk{hunk, line / colorLines}
	out, ok := v.colors[c]
	if !ok {
		out = v.color(c)
		v.colors[c] = out
	}
	return out[line%colorLines]
}

// color colors each side of a chunk for itself.
func (v *View) color(c chunk) [][]tui.TextSpan {
	lines := v.diff.Hunks[c.hunk].Lines
	lines = lines[c.n*colorLines : min((c.n+1)*colorLines, len(lines))]
	out := make([][]tui.TextSpan, len(lines))
	size := 0
	for _, l := range lines {
		size += len(l.Text)
	}
	if v.syntax == nil || size > colorBytes {
		return out
	}
	v.colored += len(lines)
	for _, without := range []byte{'+', '-'} {
		var text strings.Builder
		var at []int // the line of each line of text
		for i, l := range lines {
			if l.Sign != without {
				text.WriteString(l.Text + "\n")
				at = append(at, i)
			}
		}
		for n, s := range v.syntax.Highlight(v.diff.Name, text.String()) {
			// The context lines keep the colors of the new side.
			if n < len(at) && (without == '-' || lines[at[n]].Sign == '-') {
				out[at[n]] = s
			}
		}
	}
	return out
}
