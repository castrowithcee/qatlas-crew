package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	searchWidth  = 96
	searchHeight = 32
)

// listRow is a line of a searchList.
type listRow []span

// searchList is a window with a search line above a list. It keeps its size
// while the search changes.
type searchList struct {
	title, hint string
	// rows are the lines for the words of the search, which are in lower case.
	rows  func(m *Model, words []string, width int) []listRow
	input renaming
	first int // the first line that shows
}

type searchListLayout struct {
	box, close, input, body, button Rect
	rows                            []listRow
}

// holdsAll reports that text holds all words, which are in lower case.
func holdsAll(text string, words []string) bool {
	text = strings.ToLower(text)
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func (s *searchList) layout(m *Model) searchListLayout {
	var l searchListLayout
	if m.narrow() {
		l.box = Rect{0, 0, m.width, m.height}
		w := min(m.method.StringWidth(closeSwitch), m.width)
		l.close = Rect{m.width - w, 0, w, min(1, m.height)}
		l.input = Rect{0, 1, m.width, 1}
		rule := len(look.Divider(m.width))
		l.body = Rect{0, 2 + rule, m.width, max(m.height-2-rule, 0)}
	} else {
		w, h := min(searchWidth, m.width), min(searchHeight, m.height)
		l.box = Rect{(m.width - w) / 2, (m.height - h) / 2, w, h}
		l.close = Rect{l.box.X + max(w-4, 0), l.box.Y, min(3, w), min(1, h)}
		l.input = Rect{l.box.X + 1, l.box.Y + 1, max(w-2, 0), 1}
		l.body = Rect{l.box.X + 1, l.box.Y + 3, max(w-2, 0), max(h-6, 0)}
		l.button = Rect{l.box.X + 2, l.box.Y + max(h-2, 0), min(len(" esc Close "), max(w-4, 0)), min(1, h)}
	}
	// The column of the bar stays free, so that the text never moves.
	l.rows = s.rows(m, strings.Fields(strings.ToLower(string(s.input.text))), max(l.body.Width-1, 1))
	s.first = max(min(s.first, len(l.rows)-l.body.Height), 0)
	return l
}

func (s *searchList) gone(*Model) bool { return false }

func (s *searchList) scroll(m *Model, by int) {
	s.first = max(s.first+by, 0) // layout holds it back at the end
	m.relayout()
}

func (s *searchList) key(m *Model, k tea.Key) {
	page := max(s.layout(m).body.Height-1, 1)
	switch k.Code {
	case tea.KeyEscape, tea.KeyEnter, tea.KeyKpEnter:
		m.closePopup()
	case tea.KeyUp, tea.KeyKpUp:
		s.scroll(m, -1)
	case tea.KeyDown, tea.KeyKpDown:
		s.scroll(m, 1)
	case tea.KeyPgUp, tea.KeyKpPgUp:
		s.scroll(m, -page)
	case tea.KeyPgDown, tea.KeyKpPgDown:
		s.scroll(m, page)
	default:
		s.search(m, func() { s.input.edit(k) })
	}
}

func (s *searchList) paste(m *Model, text string) {
	s.search(m, func() { s.input.insert(text) })
}

// search shows the first match after a change of the text.
func (s *searchList) search(m *Model, change func()) {
	before := string(s.input.text)
	if change(); string(s.input.text) != before {
		s.first = 0
	}
	m.relayout()
}

func (s *searchList) place(m *Model, add func(Surface, target)) {
	l := s.layout(m)
	add(Surface{ID: "outside", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onOutside})
	add(Surface{ID: "popup", Rect: l.box}, target{kind: onPopup})
	add(Surface{ID: "choice:0", Rect: l.button}, target{kind: onOutside})
	add(Surface{ID: "popupclose", Rect: l.close}, target{kind: onOutside})
}

func (s *searchList) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		s.scroll(m, g.Steps)
	case g.Kind == Click && t.kind == onOutside:
		m.closePopup()
	}
}

func (s *searchList) bars(m *Model) []Bar {
	l := s.layout(m)
	return rowBar(l.body, len(l.rows), s.first, func(top int) {
		s.first = top
		m.relayout()
	})
}

func (s *searchList) draw(m *Model, c *canvas) *tea.Cursor {
	l := s.layout(m)
	c.ClearArea(uv.Rect(l.box.X, l.box.Y, l.box.Width, l.box.Height))
	bold, quiet := uv.Style{Attrs: uv.AttrBold}, look.Current().Quiet
	if m.narrow() {
		c.line(0, 0, l.box.Width, span{" " + s.title, bold})
		c.line(l.close.X, l.close.Y, l.close.Width, span{closeSwitch, look.Current().Button})
		c.rule(Rect{0, 2, l.box.Width, 1}, quiet)
	} else {
		if l.box.Width < 3 || l.box.Height < 3 {
			return nil
		}
		drawBox(c, l.box, look.Current().Focus)
		c.line(l.box.X+2, l.box.Y, l.box.Width-7, span{" " + s.title + " ", bold})
		c.line(l.close.X, l.close.Y, l.close.Width, span{" × ", look.Current().Button})
	}
	for y := range min(l.body.Height, len(l.rows)-s.first) {
		c.line(l.body.X, l.body.Y+y, max(l.body.Width-1, 0), l.rows[s.first+y]...)
	}
	if len(l.rows) == 0 && l.body.Height > 0 {
		c.line(l.body.X, l.body.Y, l.body.Width, span{" Nothing matches.", quiet})
	}
	c.line(l.button.X, l.button.Y, l.button.Width,
		span{" esc", look.Current().ButtonKey}, span{" Close ", look.Current().Button})
	return s.drawInput(m, c, l.input)
}

func (s *searchList) drawInput(m *Model, c *canvas, r Rect) *tea.Cursor {
	text, column := s.input.shown(m, max(r.Width-4, 1))
	c.line(r.X, r.Y, r.Width, span{" > ", look.Current().Quiet}, span{text: text})
	if text == "" {
		c.line(r.X+4, r.Y, r.Width-4, span{s.hint, look.Current().Quiet})
	}
	if x := r.X + 3 + column; x < m.width && r.Y < m.height {
		return tea.NewCursor(x, r.Y)
	}
	return nil
}
