package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const previewRowsMost = 6

// previewRow is a row of the preview. sep is what stands before it in the line:
// a line break, or nothing where it was wrapped.
type previewRow struct {
	spans []span
	text  string
	sep   string
	names []string // of the values in it
}

type snippetFillLayout struct {
	windowLayout
	preview Rect // with a column of room at both sides
	rows    []previewRow
	view    Rect // where the fields show
	parts   []formPart
	notes   []messageRow
	total   int // rows of the fields
}

func (s *snippetFill) window(m *Model) popupWindow {
	run, insert := s.button("Run", partRun), s.button("Insert", partInsert)
	main, other := &insert, &run
	if s.use.run {
		main, other = &run, &insert
	}
	main.main = true
	cancel := s.button("Cancel", partCancel)
	cancel.cancel = true
	w := popupWindow{title: clean(s.use.sn.Name, false), width: snippetFormWidth, fills: true,
		buttons: []windowButton{*main}}
	if s.canRun(m) {
		w.buttons = append(w.buttons, *other)
	}
	w.buttons = append(w.buttons, cancel)
	return w
}

func (s *snippetFill) button(label, part string) windowButton {
	return windowButton{label: label, surface: "fill:" + part, target: target{kind: onItem, action: part},
		chosen: s.focus == part}
}

// previewRows wraps the line to width.
func (m *Model) previewRows(parts []previewPart, width int) []previewRow {
	t := look.Current()
	plain := uv.Style{Bg: t.Field.Bg}
	value, empty := t.Accent, changedStyle()
	value.Attrs |= uv.AttrBold
	value.Bg, empty.Bg = t.Field.Bg, t.Field.Bg
	rows, used := []previewRow{{sep: "\n"}}, 0
	add := func(r rune, style uv.Style, name string) {
		cells := m.method.StringWidth(string(r))
		last := &rows[len(rows)-1]
		if r == '\n' || used+cells > width && used > 0 {
			sep := ""
			if r == '\n' {
				sep = "\n"
			}
			rows, used = append(rows, previewRow{sep: sep}), 0
			last = &rows[len(rows)-1]
			if r == '\n' {
				return
			}
		}
		used += cells
		last.text += string(r)
		if n := len(last.spans); n > 0 && last.spans[n-1].style == style {
			last.spans[n-1].text += string(r)
		} else {
			last.spans = append(last.spans, span{string(r), style})
		}
		if name != "" && !slices.Contains(last.names, name) {
			last.names = append(last.names, name)
		}
	}
	for _, p := range parts {
		style := plain
		switch {
		case p.empty:
			style = empty
		case p.name != "":
			style = value
		}
		for _, r := range clean(strings.ReplaceAll(p.text, "\t", "    "), true) {
			add(r, style, p.name)
		}
	}
	return rows
}

// build are the fields of the values, one below the other. why is said at the value named at.
func (s *snippetFill) build(m *Model, width int, at, why string) partBuild {
	b := partBuild{m: m, focus: s.focus, width: width}
	name := look.Current().Accent
	name.Attrs |= uv.AttrBold
	for _, n := range s.names {
		v := s.use.sn.Variables[n]
		head := []span{{m.method.Truncate(n, width, "…"), name}}
		if v.Comment != "" {
			head = append(head, span{"  " + clean(v.Comment, false), look.Current().Quiet})
		}
		b.line(head...)
		in := s.inputs[n]
		b.input(fillField(n), in, 0, width, fieldRows, "")
		b.y += fieldRows
		if n == at {
			b.message(fillField(n), formMessage{look.LevelWarning, why})
		}
		var chips []formChip
		for i, choice := range v.Choices {
			label := m.method.Truncate(clean(choice, false), max(width-4, 1), "…")
			chips = append(chips, pick(fillChoice(n, i), label, in.String() == choice, func() {
				in.Line = newValueLine(choice)
				s.followPreview = true
			}))
		}
		if len(chips) > 0 {
			b.chips(chips)
			b.y++
		}
	}
	return b
}

func (s *snippetFill) layout(m *Model) snippetFillLayout {
	w := s.window(m)
	// The column beside the content is for the mark of its scrolling.
	width := max(w.room(m)-1, 1)
	var l snippetFillLayout
	parts, err := snippetPreview(s.use.at(m.client.Pane(s.use.pane).Program), s.names, s.values())
	why := s.problem(m)
	if err != nil {
		why = err.Error()
	}
	l.rows = m.previewRows(parts, max(width-2, 1))
	at := ""
	if why != "" {
		why, at = "Not possible: "+why, s.valueAt(m)
		if at == "" {
			l.notes = m.messageRows(look.LevelWarning, width, why)
		}
	}
	// First as if the screen were all view, to know how high the window wants to be.
	shown := min(len(l.rows), previewRowsMost)
	w.rows = shown + 1 + s.build(m, width, at, why).y + len(l.notes)
	l.windowLayout = w.layout(m)
	in := l.content
	shown = min(shown, max(in.Height/3, 1), in.Height)
	l.preview = Rect{in.X, in.Y, max(in.Width-1, 0), shown}
	gap := min(1, in.Height-shown)
	l.view = Rect{in.X, in.Y + shown + gap, l.preview.Width, max(in.Height-shown-gap-len(l.notes), 0)}
	b := s.build(m, width, at, why)
	l.parts, l.total = b.parts, b.y
	s.top = keepInView(l.parts, s.focus, s.follow, s.top, l.view.Height, l.total)
	s.scrollPreview(l)
	return l
}

// scrollPreview keeps the value being typed in sight.
func (s *snippetFill) scrollPreview(l snippetFillLayout) {
	name, typing := strings.CutPrefix(s.focus, fillField(""))
	at := slices.IndexFunc(l.rows, func(r previewRow) bool { return slices.Contains(r.names, name) })
	if s.followPreview && typing && at >= 0 {
		s.ptop = min(max(s.ptop, at-l.preview.Height+1), at)
	}
	s.ptop = max(min(s.ptop, len(l.rows)-l.preview.Height), 0)
}

func (s *snippetFill) place(m *Model, add func(Surface, target)) {
	l := s.layout(m)
	l.windowLayout.place(m, add)
	add(Surface{ID: "fill:" + partPreview, Rect: l.preview}, target{kind: onItem, action: partPreview})
	placeParts(add, "fill:", l.view, s.top, l.parts)
}

func (s *snippetFill) draw(m *Model, c *canvas) *tea.Cursor {
	l := s.layout(m)
	l.windowLayout.draw(m, c)
	fill := uv.Style{Bg: look.Current().Field.Bg}
	p := l.preview
	for y := range p.Height {
		c.line(p.X, p.Y+y, p.Width, span{strings.Repeat(" ", p.Width), fill})
		if i := s.ptop + y; i < len(l.rows) {
			c.line(p.X+1, p.Y+y, max(p.Width-2, 0), l.rows[i].spans...)
		}
	}
	markText(c, s.Marked())
	drawScrollMark(c, p, s.ptop, len(l.rows))
	cursor := drawParts(c, l.view, s.top, l.parts)
	drawScrollMark(c, l.view, s.top, l.total)
	for i, n := range l.notes {
		if y := l.view.Y + l.view.Height + i; y < l.content.Y+l.content.Height {
			m.drawMessageRow(c, l.view.X, y, l.view.Width, n)
		}
	}
	s.drawFoot(m, c, l)
	return cursor
}

// drawFoot says what enter does, where there is room at the left of the buttons.
func (s *snippetFill) drawFoot(m *Model, c *canvas, l snippetFillLayout) {
	hint := "Enter goes to the next one"
	left := l.content.X + l.content.Width
	var row int
	for _, r := range l.buttonsAt {
		if r.Height > 0 && r.X < left {
			left, row = r.X, r.Y
		}
	}
	if !m.narrow() && left-l.content.X > len(hint)+1 {
		c.line(l.content.X, row, len(hint), span{hint, look.Current().Quiet})
	}
}
