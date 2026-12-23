package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// noticeExtra is what the notice takes beside its text: a blank on each side
// and the close sign with its blank.
const noticeExtra = 4

// noticeBox returns where the notice shows and its lines: what the server says
// about the saved session and what is wrong in the settings. It lies on the
// upper right of the panes, so that nothing has to move for it, and leaves at
// least half of them free.
func (m *Model) noticeBox(area Rect) (Rect, []string) {
	text, room := m.noticeText(), area.Width-noticeExtra
	if text == "" || room < 1 || area.Height < 1 {
		return Rect{}, nil
	}
	var lines []string
	width := 0
	for _, line := range strings.Split(m.method.Wrap(text, room, ""), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if most := max(area.Height/2, 1); len(lines) > most {
		lines = lines[:most]
		lines[most-1] = m.method.Truncate(lines[most-1], room-1, "") + "…"
	}
	for _, line := range lines {
		width = max(width, m.method.StringWidth(line))
	}
	if width == 0 {
		return Rect{}, nil
	}
	width += noticeExtra
	return Rect{area.X + area.Width - width, area.Y, width, len(lines)}, lines
}

// drawNotice draws the notice, if there is one, and returns where it is.
func (m *Model) drawNotice(c *canvas, area Rect) Rect {
	r, lines := m.noticeBox(area)
	for i, line := range lines {
		c.text(r.X, r.Y+i, r.Width, strings.Repeat(" ", r.Width), look.Current().Notice)
		c.text(r.X+1, r.Y+i, r.Width-noticeExtra, line, look.Current().Notice)
	}
	if r.Height > 0 {
		c.text(r.X+r.Width-2, r.Y, 1, "×", look.Current().Notice)
	}
	return r
}

// noticeText is what the notice says, cleaned.
func (m *Model) noticeText() string {
	var parts []string
	if n := m.client.Notice(); n != m.unwanted && n != "" {
		parts = append(parts, clean(n, true))
	}
	return strings.Join(append(parts, m.problems...), "\n")
}

// closeNotice hides the notice until there is another one.
func (m *Model) closeNotice() {
	m.unwanted, m.problems = m.client.Notice(), nil
	m.relayout()
}

// uncovered returns cursor, nil if one of rects lies over it.
func uncovered(cursor *tea.Cursor, rects ...Rect) *tea.Cursor {
	for _, r := range rects {
		if cursor != nil && r.contains(cursor.X, cursor.Y) {
			return nil
		}
	}
	return cursor
}
