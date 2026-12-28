package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// drawSearchBox draws the search field l in r, framed where r has the rows, and returns its cursor.
func (m *Model) drawSearchBox(c *canvas, r Rect, l *line.Line, hint string, focused bool) *tea.Cursor {
	if r.Width <= 0 || r.Height <= 0 {
		return nil
	}
	rows, x, y := look.SearchBox(m.iconStyles(), l, hint, r.Width, r.Height, focused)
	drawStyled(c, r, strings.Join(rows, "\n"))
	m.markIcons(c, r, look.IconNames()...)
	if !focused || x >= r.Width || r.X+x >= m.width {
		return nil
	}
	return tea.NewCursor(r.X+x, r.Y+y)
}

// searchBoxGesture puts the cursor into the search field l in r and selects there.
func (m *Model) searchBoxGesture(l *line.Line, r Rect, g Gesture) bool {
	x, _, _ := look.SearchText(m.iconStyles(), r.Width, r.Height)
	return LineGesture(l, g, x, m.method.StringWidth)
}
