package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// programCursor is the cursor of a program in the frame being drawn.
type programCursor struct {
	at    *tea.Cursor // tells it from a cursor of qcrew's own
	shown proto.Cursor
}

// cursor is that of the focused program, hidden or not. placeCursor tells it
// apart from those of qcrew's own fields.
func (m *Model) cursor(tiles []tile) *tea.Cursor {
	for _, t := range tiles {
		if !t.focused || t.screen == nil {
			continue
		}
		at, ok := m.reportedCursor(t)
		x, y := int(at.X), int(at.Y)
		if !ok || x >= t.inner.Width || y >= t.inner.Height || t.inner.X+x >= m.width || t.inner.Y+y >= m.height {
			continue
		}
		c := tea.NewCursor(t.inner.X+x, t.inner.Y+y)
		m.host.program = &programCursor{at: c, shown: at}
		return c
	}
	return nil
}

// reportedCursor is the cursor of t as it shows, false for a view scrolled away
// from it.
func (m *Model) reportedCursor(t tile) (proto.Cursor, bool) {
	at := t.screen.Cursor
	if m.mode.kind == copyModeOn {
		return at, true // that of copy mode, which may stand in the scrollback
	}
	scrolled := t.screen.Scroll.Offset > 0
	if scrolled && !at.Visible {
		return at, false
	}
	if m.host.settles() && m.host.pane == t.id {
		at = m.host.settle.report(at, m.now())
	}
	if m.cursorSettings().RevealHidden {
		at.Visible = !scrolled
		if at.Visible {
			at.Shape, at.Blinking = proto.CursorBlock, false
		}
	}
	return at, true
}

// cursorStyle is the DECSCUSR parameter of at, 0 for the shape of the terminal.
func cursorStyle(at proto.Cursor) int {
	var style int
	switch at.Shape {
	case proto.CursorBlock, proto.CursorHollow:
		style = 2
	case proto.CursorUnderline:
		style = 4
	case proto.CursorBar:
		style = 6
	default:
		return 0
	}
	if at.Blinking {
		style--
	}
	return style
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
