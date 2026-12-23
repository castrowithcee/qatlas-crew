package diffview

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	noBreakMark   = " (no line break)"
	shortenedMark = " (shortened)"
	// tabStop is how many columns a tab fills up to.
	tabStop = 4
)

// Draw returns at most height lines of at most width cells, with a scrollbar in
// the last column where not all rows fit.
func (v *View) Draw(width, height int) []string {
	v.Arrange(width)
	v.height = max(height, 0)
	v.clamp()
	body := width
	if len(v.rows) > height {
		body--
	}
	out := make([]string, 0, min(height, len(v.rows)))
	for i := v.top; i < min(v.top+height, len(v.rows)); i++ {
		out = append(out, v.pointer(i)+v.drawRow(v.rows[i], body-len(v.pointer(i))))
	}
	if body < width {
		from, size := v.thumb()
		for y := range out {
			mark := "│"
			if y >= from && y < from+size {
				mark = "┃"
			}
			out[y] = tui.Pad(out[y], body) + v.styles.Render(tui.StyleHint, mark)
		}
	}
	return out
}

// thumb is where the thumb of the scrollbar is and how long.
func (v *View) thumb() (from, size int) {
	all := len(v.rows)
	if all <= v.height || v.height <= 0 {
		return 0, 0
	}
	size = max(v.height*v.height/all, 1)
	hidden := all - v.height
	return (v.top*(v.height-size) + hidden/2) / hidden, size
}

// OnBar reports that the column x of the last drawing holds the scrollbar.
func (v *View) OnBar(x int) bool { return len(v.rows) > v.height && x == v.width-1 }

// Drag takes the thumb to the row y of the last drawing.
func (v *View) Drag(y int) {
	_, size := v.thumb()
	room := v.height - size
	if room <= 0 {
		return
	}
	v.top = (min(max(y-size/2, 0), room)*(len(v.rows)-v.height) + room/2) / room
	v.clamp()
}

func (v *View) drawRow(r row, width int) string {
	h := v.diff.Hunks[r.hunk]
	if r.old < 0 && r.now < 0 {
		head := fmt.Sprintf("@@ -%d,%d +%d,%d @@ %s", h.OldStart, h.OldLines, h.NewStart, h.NewLines, h.Section)
		return v.styles.Render(tui.StyleActive, v.styles.Truncate(tui.Escape(strings.TrimSpace(head)), width))
	}
	if !v.split {
		at := v.at[r.hunk][r.old]
		gutter := v.mark(r.hunk, r.old) + v.number(at.old) + " " + v.number(at.now) + " "
		return v.styles.Render(tui.StyleHint, gutter) + v.cell(r.hunk, r.old, width-len(gutter))
	}
	half := (width - 1) / 2
	side := func(j int, old bool, width int) string {
		if j < 0 {
			return ""
		}
		n := v.at[r.hunk][j].now
		if old {
			n = v.at[r.hunk][j].old
		}
		gutter := v.mark(r.hunk, j) + v.number(n) + " "
		return v.styles.Render(tui.StyleHint, gutter) + v.cell(r.hunk, j, width-len(gutter))
	}
	return tui.Pad(side(r.old, true, half), half) + v.styles.Render(tui.StyleHint, "│") + side(r.now, false, width-half-1)
}

func (v *View) number(n int) string {
	s := ""
	if n > 0 {
		s = strconv.Itoa(n)
	}
	return strings.Repeat(" ", max(v.digits-len(s), 0)) + s
}

var signStyles = map[byte]tui.TextStyle{'-': tui.StyleFail, '+': tui.StyleOK, ' ': tui.StyleText}

// cell draws the sign and the text of a line in at most width cells.
func (v *View) cell(hunk, j, width int) string {
	v.drawn++
	l := v.diff.Hunks[hunk].Lines[j]
	mark := ""
	if l.Shortened {
		mark += shortenedMark
	}
	if l.NoBreak && l.Sign != ' ' {
		mark += noBreakMark
	}
	out := v.styles.Render(signStyles[l.Sign], string(rune(l.Sign))) + " "
	room := max(width-2-len(mark), 0)
	out += v.text(strings.TrimSuffix(l.Text, "\r"), v.spans(hunk, j), room)
	if mark != "" {
		out += v.styles.Render(tui.StyleWarn, mark)
	}
	return tui.Clip(out, width)
}

// text draws the part of a line from the column left on, at most room cells.
// Nothing after it is looked at. Control and bidirectional characters show as
// their escapes.
func (v *View) text(line string, spans []tui.TextSpan, room int) string {
	var out, part strings.Builder
	style := tui.StyleText
	flush := func(next tui.TextStyle) {
		if part.Len() > 0 {
			out.WriteString(v.styles.Render(style, part.String()))
			part.Reset()
		}
		style = next
	}
	col, used := 0, 0
	for i := 0; i < len(line) && used < room; {
		r, n := utf8.DecodeRuneInString(line[i:])
		if next := styleAt(spans, i); next != style {
			flush(next)
		}
		s := shown(r, col)
		i += n
		w := lipgloss.Width(s)
		from := col
		col += w
		switch {
		case col <= v.left:
			continue
		case from < v.left: // cut by the left edge
			s = strings.Repeat(" ", col-v.left)
			w = col - v.left
		}
		if used+w > room {
			break
		}
		used += w
		part.WriteString(s)
	}
	flush(style)
	return out.String()
}

// shown is how a character stands at column col.
func shown(r rune, col int) string {
	switch {
	case r == '\t':
		return strings.Repeat(" ", tabStop-col%tabStop)
	case r >= ' ' && r < 0x7f:
		return string(r)
	}
	return tui.Escape(string(r))
}

var roles = map[tui.TextRole]tui.TextStyle{
	tui.TextRoleKey: tui.StyleSyntaxKey, tui.TextRoleString: tui.StyleSyntaxString,
	tui.TextRoleNumber: tui.StyleSyntaxNumber, tui.TextRoleComment: tui.StyleSyntaxComment,
	tui.TextRoleKeyword: tui.StyleSyntaxKeyword, tui.TextRoleType: tui.StyleSyntaxType,
	tui.TextRoleFunction: tui.StyleSyntaxFunction,
}

func styleAt(spans []tui.TextSpan, i int) tui.TextStyle {
	for _, s := range spans {
		if i >= s.Start && i < s.End {
			if style, ok := roles[s.Role]; ok {
				return style
			}
			break
		}
	}
	return tui.StyleText
}
