package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// The keyboard and the mouse of the page of the values.

// newValueLine is a field with a value, which may have several lines.
func newValueLine(text string) line.Line {
	l := line.Line{Breaks: true}
	l.Insert(text)
	return l
}

func (s *snippetFill) key(m *Model, k tea.Key) {
	enter := k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter
	switch {
	case keyName(k) == "ctrl+enter":
		if s.canRun(m) && !k.IsRepeat {
			s.submit(m, true)
		}
	case k.Code == tea.KeyEscape:
		s.cancel(m)
	case k.Code == tea.KeyTab && k.Mod&^tea.ModShift == 0:
		s.move(m, k.Mod&tea.ModShift != 0)
	case k.Code == tea.KeyPgUp || k.Code == tea.KeyKpPgUp:
		s.scroll(m, &s.ptop, -1)
	case k.Code == tea.KeyPgDown || k.Code == tea.KeyKpPgDown:
		s.scroll(m, &s.ptop, 1)
	default:
		s.partKey(m, k, enter)
	}
}

// partKey is for the field or button with the keyboard.
func (s *snippetFill) partKey(m *Model, k tea.Key, enter bool) {
	part, ok := s.part(m, s.focus)
	if ok && (enter || k.Code == tea.KeySpace && part.field == nil) {
		if l := s.layout(m); shownPart(l.view, s.top, part.r).Height == 0 {
			s.typed(m)
			return
		}
	}
	switch {
	case !ok:
		if enter || k.Code == tea.KeySpace {
			s.act(m, s.focus)
		}
	case part.field == nil:
		if enter || k.Code == tea.KeySpace {
			part.act()
			m.relayout()
		}
	case enter:
		s.next(m)
	default:
		part.field.edit(m, k)
		s.typed(m)
	}
}

func (s *snippetFill) typed(m *Model) {
	s.follow, s.followPreview = true, true
	m.relayout()
}

// next goes to the field below, and from the last one does the main action.
func (s *snippetFill) next(m *Model) {
	i := slices.Index(s.names, strings.TrimPrefix(s.focus, fillField("")))
	if i < 0 || i+1 >= len(s.names) {
		s.submit(m, s.use.run)
		return
	}
	s.focus = fillField(s.names[i+1])
	s.typed(m)
}

// act is what a button of the foot does.
func (s *snippetFill) act(m *Model, key string) {
	switch key {
	case partRun:
		s.submit(m, true)
	case partInsert:
		s.submit(m, false)
	case partCancel:
		s.cancel(m)
	}
}

// order are the parts that can have the keyboard, as tab goes through them.
func (s *snippetFill) order(m *Model) []string {
	l := s.layout(m)
	var out []string
	for _, p := range l.parts {
		if p.key != "" {
			out = append(out, p.key)
		}
	}
	for _, i := range footOrder(l.buttons) {
		out = append(out, l.buttons[i].target.action)
	}
	return out
}

func (s *snippetFill) move(m *Model, back bool) {
	order := s.order(m)
	by := 1
	if back {
		by = len(order) - 1
	}
	s.focus = order[(max(slices.Index(order, s.focus), 0)+by)%len(order)]
	s.typed(m)
}

func (s *snippetFill) part(m *Model, key string) (formPart, bool) {
	parts := s.layout(m).parts
	i := slices.IndexFunc(parts, func(p formPart) bool { return p.key == key })
	if i < 0 {
		return formPart{}, false
	}
	return parts[i], true
}

func (s *snippetFill) paste(m *Model, text string) {
	if part, ok := s.part(m, s.focus); ok && part.field != nil {
		part.field.Insert(text)
		s.typed(m)
	}
}

// scroll moves the fields or the preview, which then stay where they are put.
func (s *snippetFill) scroll(m *Model, top *int, by int) {
	*top, s.follow, s.followPreview = *top+by, false, false
	m.relayout()
}

func (s *snippetFill) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep:
		s.wheel(m, t, g)
	case t.action == partPreview && s.Gesture(s.selectable(m), g, g.X, g.Y):
		m.dirty = true
	case t.kind == onOutside:
		if g.Kind == Click {
			s.cancel(m)
		}
	case t.kind == onItem:
		s.itemGesture(m, t, g)
	}
}

func (s *snippetFill) wheel(m *Model, t target, g Gesture) {
	switch {
	case g.Sideways:
	case t.action == partPreview:
		before := s.ptop
		s.scroll(m, &s.ptop, g.Steps*wheelRows)
		if s.layout(m); s.ptop == before { // the preview is at its end, so the fields go on
			s.scroll(m, &s.top, g.Steps*wheelRows)
		}
	default:
		s.scroll(m, &s.top, g.Steps*wheelRows)
	}
}

func (s *snippetFill) itemGesture(m *Model, t target, g Gesture) {
	part, ok := s.part(m, t.action)
	switch {
	case ok && part.field != nil:
		if m.fieldGesture(part.field, g) {
			s.focus, s.followPreview = part.key, true
			m.relayout()
		}
	case !clicked(g):
	case ok:
		s.focus = part.key
		part.act()
		m.relayout()
	default:
		s.act(m, t.action)
	}
}

// selectable is the text of the preview that the mouse selects.
func (s *snippetFill) selectable(m *Model) Text {
	return Text{
		Area: func() TextArea {
			l := s.layout(m)
			at := Rect{l.preview.X + 1, l.preview.Y, max(l.preview.Width-2, 0), l.preview.Height}
			return TextArea{Area: at, Top: s.ptop, Len: len(l.rows), Width: m.method.StringWidth,
				Row: func(i int) TextRow { return TextRow{X: at.X, Text: l.rows[i].text, Sep: l.rows[i].sep} }}
		},
		Scroll: func(by int) { s.scroll(m, &s.ptop, by) },
	}
}
