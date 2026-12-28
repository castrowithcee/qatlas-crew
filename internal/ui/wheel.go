package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// wheelRows are the lines one step of the wheel moves the content of a window.
const wheelRows = tui.WheelTextLines

// The wheel moves only the view, so a marked entry may be out of sight. A key or button that acts on it then brings it
// back first and does nothing else.

// outOfView reports that entry at is none of the rows entries shown from first on.
func outOfView(at, first, rows int) bool { return at < first || at >= first+rows }

// follower scrolls a list to its marked entry when that or the room for it has changed.
type follower struct{ at, rows int }

func (f *follower) view(first, at, rows, total int) int {
	if now := (follower{at + 1, rows}); now != *f {
		*f = now
		first = max(min(first, at), at-max(rows, 1)+1)
	}
	return max(min(first, total-rows), 0)
}

// wheeled is the first entry after steps of the wheel, each past at least wheelRows lines.
func (l sideList) wheeled(steps int) int {
	at := l.first
	for n := 0; n < max(steps, -steps)*wheelRows; {
		next := at + 1
		if steps < 0 {
			next = at - 1
		}
		if next < 0 || next >= len(l.heights) {
			break
		}
		n += l.height(min(at, next))
		at = next
	}
	return at
}

// reveal brings the chosen row back into view and reports whether the wheel or the bar had taken it out.
func (s *searchList) reveal(m *Model) bool {
	l := s.layout(m)
	at := s.chosenRow(l.rows)
	if at < 0 || l.body.Height <= 0 || !outOfView(at, s.first, l.body.Height) {
		return false
	}
	s.shown = listPlace{}
	m.relayout()
	return true
}

// revealControl brings the control with the keyboard back into view for a key that would act on it, and reports whether it was
// out of it.
func (p *settingsPage) revealControl(m *Model, l settingsLayout, k tea.Key) bool {
	switch k.Code {
	case tea.KeyEnter, tea.KeyKpEnter, tea.KeySpace, tea.KeyLeft, tea.KeyKpLeft, tea.KeyRight, tea.KeyKpRight,
		tea.KeyUp, tea.KeyKpUp, tea.KeyDown, tea.KeyKpDown:
	default:
		return false
	}
	if p.at >= len(l.controls) || l.body.Height == 0 || p.controlRect(l, p.at).Width > 0 {
		return false
	}
	p.focus(m, p.at)
	return true
}

// revealTyped scrolls the typed value back into view and reports whether it was out of it.
func (p *settingsPage) revealTyped(m *Model, l settingsLayout) bool {
	y := slices.IndexFunc(l.lines, func(line settingsLine) bool { return line.input })
	if y < 0 || l.body.Height == 0 || !outOfView(y, p.first, l.body.Height) {
		return false
	}
	p.first = max(min(p.first, y-1), y-l.body.Height+1, 0)
	m.relayout()
	return true
}
