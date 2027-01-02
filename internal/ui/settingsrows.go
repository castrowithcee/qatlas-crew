package ui

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	fieldLeast      = 14 // columns of a field with a list or a typed value
	unitNumberWidth = 6  // of the number in a field with a unit
	textLeast       = 24 // columns beside the value, else it goes below
	settingsGapX    = 2  // between the text and the value
)

// content makes the lines of the items. The last column of the body is left to the scrollbar.
func (p *settingsPage) content(m *Model, l *settingsLayout) {
	width := max(l.body.Width-1, 1)
	for _, problem := range p.file.Problems {
		l.lines = append(l.lines, messageLines(m.messageRows(look.LevelWarning, width, problem.Error()))...)
	}
	section := settingsSections[p.section]
	if p.file.Blocked != "" && (p.searching() || section.load == nil || section.name == sectionKeys) {
		if len(p.file.Problems) == 0 {
			l.lines = append(l.lines, messageLines(m.messageRows(look.LevelCritical, width, p.file.Blocked))...)
		}
		l.items = nil
		return
	}
	control := 0
	for _, it := range l.items {
		control = p.row(m, l, it, control, width)
	}
}

func messageLines(rows []messageRow) (out []settingsLine) {
	for _, row := range rows {
		out = append(out, settingsLine{said: row})
	}
	return out
}

func wrapLines(m *Model, text string, style uv.Style, width int) []settingsLine {
	var out []settingsLine
	for _, s := range wrapped(m, text, width) {
		out = append(out, settingsLine{spans: []span{{s, style}}})
	}
	return out
}

// noteLines is the message below the value of the setting key, if the note is about it.
func (p *settingsPage) noteLines(m *Model, key string, width int) []settingsLine {
	if p.noteKey == "" || key != p.noteKey {
		return nil
	}
	return messageLines(m.messageRows(p.level, width, p.note))
}

// row adds the lines of one item: the name and what explains it at the left, the value or the actions at the right,
// and a blank line below. In the narrow view the value goes below the text. first is the number of its first control.
func (p *settingsPage) row(m *Model, l *settingsLayout, it settingsItem, first, width int) int {
	next := first + len(it.controls)
	if it.head {
		l.lines = append(l.lines, settingsLine{spans: []span{{it.label, uv.Style{Fg: look.Current().Accent.Fg, Attrs: uv.AttrBold}}}},
			settingsLine{})
		return next
	}
	editing := it.key != "" && it.key == p.editing
	natural := -1
	for _, c := range it.controls {
		natural += m.method.StringWidth(p.controlLabel(m, c, width)+unitLabel(c)) + 1
	}
	beside := it.label != "" && !editing && len(it.controls) > 0 && !m.narrow() && width-natural-settingsGapX >= textLeast
	textWidth := width
	if beside {
		textWidth = width - natural - settingsGapX
	}
	text := rowText(m, it, textWidth)
	var values []settingsLine
	if !editing && len(it.controls) > 0 {
		values = p.controlLines(m, it.controls, first, width)
	}
	switch {
	case beside:
		l.lines = append(l.lines, joinLines(m, text, values[0], textWidth+settingsGapX)...)
	case editing:
		l.lines = append(append(l.lines, text...), settingsLine{input: true}, settingsLine{})
	default:
		l.lines = append(append(l.lines, text...), values...)
	}
	l.lines = append(append(l.lines, p.noteLines(m, it.key, width)...), settingsLine{})
	return next
}

// rowText is the name of an item, its state and what explains it.
func rowText(m *Model, it settingsItem, width int) []settingsLine {
	var out []settingsLine
	bold := uv.Style{Attrs: uv.AttrBold}
	mark := it.mark
	if mark.text != "" {
		mark.text += " "
	}
	markWidth := m.method.StringWidth(mark.text)
	switch {
	case it.state != "" && markWidth+m.method.StringWidth(it.label)+2+m.method.StringWidth(it.state) <= width:
		out = append(out, settingsLine{spans: []span{mark, {it.label, bold}, {"  " + it.state, look.Current().Quiet}}})
	case it.label != "":
		out = append(out, wrapLines(m, it.label, bold, max(width-markWidth, 1))...)
		out[0].spans = append([]span{mark}, out[0].spans...)
		if it.state != "" {
			out = append(out, wrapLines(m, it.state, look.Current().Quiet, width)...)
		}
	}
	if it.hint != "" {
		out = append(out, wrapLines(m, it.hint, look.Current().Quiet, width)...)
	}
	return out
}

// joinLines puts value at column x of the first line of text.
func joinLines(m *Model, text []settingsLine, value settingsLine, x int) []settingsLine {
	used := 0
	for _, s := range text[0].spans {
		used += m.method.StringWidth(s.text)
	}
	text[0].spans = append(append(text[0].spans, span{text: strings.Repeat(" ", max(x-used, 0))}), value.spans...)
	for _, h := range value.hits {
		h.x += x
		text[0].hits = append(text[0].hits, h)
	}
	return text
}

// controlLabel is a control as it shows.
func (p *settingsPage) controlLabel(m *Model, c settingsControl, width int) string {
	room := max(width-2, 1)
	switch c.kind {
	case listControl:
		text := m.method.Truncate(c.label, max(room-2, 1), "…")
		return " " + m.pad(text, max(min(fieldLeast, width)-4, m.method.StringWidth(text))) + " ▾ "
	case valueControl:
		if c.unit != "" {
			pad := max(unitNumberWidth-m.method.StringWidth(c.label), 0)
			return " " + strings.Repeat(" ", pad) + c.label + " "
		}
		text := m.method.Truncate(c.label, room, "…")
		return " " + m.pad(text, max(min(fieldLeast, width)-2, m.method.StringWidth(text))) + " "
	}
	return " " + m.method.Truncate(look.Labeled(m.iconStyles(), c.label), room, "…") + " "
}

// unitLabel is what stands behind the field of a control, outside it.
func unitLabel(c settingsControl) string {
	if c.unit == "" {
		return ""
	}
	return " " + c.unit
}

func (p *settingsPage) controlStyle(c settingsControl) uv.Style {
	t := look.Current()
	switch {
	case c.kind == switchControl && c.on:
		return uv.Style{Fg: t.Idle}
	case c.kind == switchControl:
		return t.Quiet
	case c.kind == listControl && c.key == p.list:
		return t.Selected
	case c.muted:
		return uv.Style{Fg: t.Quiet.Fg, Bg: t.Field.Bg}
	case c.kind == listControl || c.kind == valueControl:
		return t.Field
	case c.on:
		return t.ButtonAccent
	}
	return t.Button
}

// controlLines puts the controls side by side, those that do not fit below. first is the number of the first one.
func (p *settingsPage) controlLines(m *Model, controls []settingsControl, first, width int) []settingsLine {
	var lines []settingsLine
	line, x := settingsLine{}, 0
	for i, c := range controls {
		label, unit := p.controlLabel(m, c, width), unitLabel(c)
		field := m.method.StringWidth(label)
		w := field + m.method.StringWidth(unit)
		if x > 0 && x+w > width {
			lines, line, x = append(lines, line), settingsLine{}, 0
		}
		style := p.controlStyle(c)
		if first+i == p.at && !p.inSources && !p.inSearch {
			style.Underline = uv.UnderlineSingle
		}
		line.spans = append(line.spans, span{label, style}, span{text: unit}, span{text: " "})
		line.hits = append(line.hits, settingsHit{x, field, first + i})
		x += w + 1
	}
	return append(lines, line)
}
