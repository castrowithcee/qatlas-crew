package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// cursor is that of the focused program.
func (m *Model) cursor(tiles []tile) *tea.Cursor {
	for _, t := range tiles {
		if !t.focused || t.screen == nil || !t.screen.Cursor.Visible {
			continue
		}
		at := t.screen.Cursor
		x, y := int(at.X), int(at.Y)
		if x >= t.inner.Width || y >= t.inner.Height || t.inner.X+x >= m.width || t.inner.Y+y >= m.height {
			continue
		}
		c := tea.NewCursor(t.inner.X+x, t.inner.Y+y)
		c.Shape, c.Blink = cursorShapes[at.Shape], at.Blinking
		return c
	}
	return nil
}

var cursorShapes = map[proto.CursorShape]tea.CursorShape{
	proto.CursorBlock: tea.CursorBlock, proto.CursorHollow: tea.CursorBlock,
	proto.CursorBar: tea.CursorBar, proto.CursorUnderline: tea.CursorUnderline,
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
