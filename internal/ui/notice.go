package ui

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// noticeExtra is what the notice takes beside its text: a blank on each side
// and the close sign with its blank.
const noticeExtra = 4

var noticeStyle = uv.Style{Fg: ansi.Black, Bg: ansi.Yellow, Attrs: uv.AttrBold}

// noticeBox returns where the notice of the server shows and its lines. It
// lies on the upper right of the panes, so that nothing has to move for it,
// and leaves at least half of them free.
func (m *Model) noticeBox(area Rect) (Rect, []string) {
	text, room := m.client.Notice(), area.Width-noticeExtra
	if text == "" || text == m.unwanted || room < 1 || area.Height < 1 {
		return Rect{}, nil
	}
	var lines []string
	width := 0
	for _, line := range strings.Split(m.method.Wrap(clean(text, true), room, ""), "\n") {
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
		c.text(r.X, r.Y+i, r.Width, strings.Repeat(" ", r.Width), noticeStyle)
		c.text(r.X+1, r.Y+i, r.Width-noticeExtra, line, noticeStyle)
	}
	if r.Height > 0 {
		c.text(r.X+r.Width-2, r.Y, 1, "×", noticeStyle)
	}
	return r
}

// closeNotice hides the notice until the server has another one.
func (m *Model) closeNotice() {
	m.unwanted = m.client.Notice()
	m.relayout()
}
