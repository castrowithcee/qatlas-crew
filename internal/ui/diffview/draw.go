package diffview

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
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
		p := v.pointer(i)
		out = append(out, v.styles.Render(tui.StyleTitle, p)+v.drawRow(v.rows[i], body-len(p)))
	}
	if body < width {
		for y := range out {
			out[y] = tui.Pad(out[y], body) + v.bar().Cell(v.styles, y)
		}
	}
	return out
}

func (v *View) bar() look.Scrollbar {
	return look.Scrollbar{Total: len(v.rows), Height: v.height, Top: v.top}
}

// OnBar reports that the column x of the last drawing holds the scrollbar.
func (v *View) OnBar(x int) bool { return len(v.rows) > v.height && x == v.width-1 }

// Drag takes the thumb to the row y of the last drawing.
func (v *View) Drag(y int) {
	v.top = v.bar().TopAt(y)
	v.clamp()
}

func (v *View) drawRow(r row, width int) string {
	h := v.diff.Hunks[r.hunk]
	if r.old < 0 && r.now < 0 {
		head := fmt.Sprintf("@@ -%d,%d +%d,%d @@ %s", h.OldStart, h.OldLines, h.NewStart, h.NewLines, h.Section)
		head = v.styles.Truncate(tui.Escape(strings.TrimSpace(head)), width)
		if v.fills == nil {
			return v.styles.Render(tui.StyleActive, head)
		}
		return lipgloss.NewStyle().Foreground(v.fills.HeadText).Background(v.fills.Head).Render(tui.Pad(head, width))
	}
	if !v.split {
		at := v.at[r.hunk][r.old]
		return v.side(r.hunk, r.old, v.number(at.old)+" "+v.number(at.now)+" ", width)
	}
	half := (width - 1) / 2
	side := func(j int, old bool, width int) string {
		if j < 0 {
			// Beside a change the missing side is an area of its own.
			if v.fills == nil {
				return ""
			}
			return v.blank(v.fills.Empty, width)
		}
		n := v.at[r.hunk][j].now
		if old {
			n = v.at[r.hunk][j].old
		}
		return v.side(r.hunk, j, v.number(n)+" ", width)
	}
	return tui.Pad(side(r.old, true, half), half) + v.styles.Render(tui.StyleHint, "│") + side(r.now, false, width-half-1)
}

// side draws the mark, the numbers and the text of a line over width cells.
func (v *View) side(hunk, j int, numbers string, width int) string {
	fill := v.fill(v.diff.Hunks[hunk].Lines[j].Sign)
	mark := v.mark(hunk, j)
	gutter := ""
	if mark == "*" {
		gutter = v.paint(tui.StyleTitle, fill.Line).Styled(mark) + v.paint(tui.StyleHint, fill.Line).Styled(numbers)
	} else {
		gutter = v.paint(tui.StyleHint, fill.Line).Styled(mark + numbers)
	}
	return gutter + v.cell(hunk, j, width-len(mark)-len(numbers))
}

// fill is the fill of a line with the sign, none for context.
func (v *View) fill(sign byte) look.DiffFill {
	switch {
	case v.fills == nil:
	case sign == '-':
		return v.fills.Del
	case sign == '+':
		return v.fills.Add
	}
	return look.DiffFill{}
}

// paint is the style t on the fill bg, nil for none. Drawing takes most of its
// time with styles, so each is made once.
func (v *View) paint(t tui.TextStyle, bg color.Color) *uv.Style {
	key := paintKey{t, bg}
	if s, ok := v.paints[key]; ok {
		return s
	}
	from := v.styles.Style(t)
	fg := from.GetForeground()
	if bg != nil {
		fg = v.fills.On(fg, bg)
	}
	s := &uv.Style{Fg: fg, Bg: bg}
	if _, none := fg.(lipgloss.NoColor); none {
		s.Fg = nil
	}
	for attr, on := range map[uint8]bool{
		uv.AttrBold: from.GetBold(), uv.AttrFaint: from.GetFaint(), uv.AttrItalic: from.GetItalic(),
		uv.AttrReverse: from.GetReverse(),
	} {
		if on {
			s.Attrs |= attr
		}
	}
	if from.GetUnderline() {
		s.Underline = uv.UnderlineSingle
	}
	v.paints[key] = s
	return s
}

type paintKey struct {
	style tui.TextStyle
	bg    color.Color
}

func (v *View) blank(bg color.Color, width int) string {
	if width <= 0 {
		return ""
	}
	s := strings.Repeat(" ", width)
	if bg == nil {
		return s
	}
	return (&uv.Style{Bg: bg}).Styled(s)
}

func (v *View) number(n int) string {
	s := ""
	if n > 0 {
		s = strconv.Itoa(n)
	}
	return strings.Repeat(" ", max(v.digits-len(s), 0)) + s
}

var signStyles = map[byte]tui.TextStyle{'-': tui.StyleFail, '+': tui.StyleOK, ' ': tui.StyleText}

// cell draws the sign and the text of a line in at most width cells, on its
// fill over exactly that many.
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
	k := ink{fill: v.fill(l.Sign), spans: v.spans(hunk, j)}
	if k.fill.Line != nil {
		k.words = v.words(hunk, j)
	} else if l.Sign != ' ' && v.fills == nil && !v.styles.Profile().Colorless() {
		// Without fills the whole text of a changed line has its color.
		k.plain = signStyles[l.Sign]
	}
	out := v.paint(signStyles[l.Sign], k.fill.Line).Styled(string(rune(l.Sign))) + v.blank(k.fill.Line, 1)
	room := max(width-2-len(mark), 0)
	text, used := v.text(strings.TrimSuffix(l.Text, "\r"), k, room)
	out += text
	if mark != "" {
		out += v.paint(tui.StyleWarn, k.fill.Line).Styled(mark)
	}
	if width < 2+len(mark) {
		return tui.Clip(out, width)
	}
	if k.fill.Line != nil {
		out += v.blank(k.fill.Line, room-used)
	}
	return out
}

// ink is how the text of a line is colored.
type ink struct {
	fill  look.DiffFill
	plain tui.TextStyle // one color instead of the syntax colors, unless StyleText
	spans []tui.TextSpan
	words []span // what changed inside the line
}

// at is the style of the byte i and whether it changed.
func (k ink) at(i int) (tui.TextStyle, bool) {
	changed := slices.ContainsFunc(k.words, func(s span) bool { return i >= s.start && i < s.end })
	if k.plain != tui.StyleText {
		return k.plain, changed
	}
	return styleAt(k.spans, i), changed
}

// text draws the part of a line from the column left on, at most room cells.
// Nothing after it is looked at. Control and bidirectional characters show as
// their escapes. used is how many cells the text takes.
func (v *View) text(line string, k ink, room int) (string, int) {
	var out, part strings.Builder
	style, changed := tui.StyleText, false
	flush := func() {
		if part.Len() == 0 {
			return
		}
		bg := k.fill.Line
		if changed {
			bg = k.fill.Word
		}
		s := v.paint(style, bg)
		if k.plain != tui.StyleText {
			light := *s
			light.Attrs &^= uv.AttrBold
			s = &light
		}
		out.WriteString(s.Styled(part.String()))
		part.Reset()
	}
	col, used := 0, 0
	for i := 0; i < len(line) && used < room; {
		r, n := utf8.DecodeRuneInString(line[i:])
		if next, marked := k.at(i); next != style || marked != changed {
			flush()
			style, changed = next, marked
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
	flush()
	return out.String(), used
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
