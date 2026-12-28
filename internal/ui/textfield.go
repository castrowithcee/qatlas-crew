package ui

import (
	uv "github.com/charmbracelet/ultraviolet"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// actField is what the mouse does in a field to type in: it puts the cursor
// there and selects.
const actField = "field"

// searchFrame are the cells of the badge of copy mode around the text of a search.
const searchFrame = 5

// searchBadge is the width of the badge of copy mode with a framed search box.
const searchBadge = 40

// ownClipboard is the clipboard for the fields of the frame.
type ownClipboard struct{ m *Model }

func (o ownClipboard) Copy(text string) { o.m.clip = text }
func (o ownClipboard) Paste()           { o.m.pasteKey() }

// LineGesture lets the left button put the cursor into an input and select. The
// text starts at column offset of the surface. It reports whether the gesture
// was one for an input.
func LineGesture(l *line.Line, g Gesture, offset int, width line.Width) bool {
	if g.Button != Left {
		return false
	}
	at := g.LX - offset
	switch g.Kind {
	case Click:
		l.Point(at, false, width)
	case DoubleClick:
		l.PointWord(at, width)
	case DragStart:
		from, _ := g.Origin()
		if g.Double {
			l.PointWord(from-offset, width)
		} else {
			l.Point(from-offset, false, width)
		}
		l.Point(at, true, width)
	case DragMove, DragEnd:
		l.Point(at, true, width)
	default:
		return false
	}
	return true
}

// fieldGesture is LineGesture for a field with a blank before its text.
func (m *Model) fieldGesture(in *renaming, g Gesture) bool {
	return LineGesture(&in.Line, g, 1, m.method.StringWidth)
}

// renameGesture is for the name of a tab typed in its row.
func (m *Model) renameGesture(g Gesture) {
	if m.rename != nil && m.fieldGesture(m.rename, g) {
		m.relayout()
	}
}

// placeField makes the field of a window react to the mouse.
func placeField(add func(Surface, target), r Rect) {
	add(Surface{ID: "field", Rect: r}, target{kind: onItem, action: actField, row: -1})
}

// drawInput draws the text of an input in r and returns the column of the
// cursor. The selection shows only while the input has the keyboard.
func (m *Model) drawInput(c *canvas, r Rect, l *line.Line, style uv.Style, focused bool) int {
	v, marked := l.Show(r.Width, m.method.StringWidth), style
	if focused {
		marked.Attrs ^= uv.AttrReverse
	}
	c.line(r.X, r.Y, r.Width, span{v.Before, style}, span{v.Selected, marked}, span{v.After, style})
	return v.Cursor
}

// sign says which way the search of copy mode goes.
func (k keyMode) sign() string {
	if k.backward {
		return "?"
	}
	return "/"
}

// searchField is where the text of the search in copy mode is typed, empty if
// none is.
func (m *Model) searchField(l layout) Rect {
	if m.mode.search == nil {
		return Rect{}
	}
	if m.narrow() {
		return Rect{l.foot.X + 2, l.foot.Y, max(l.foot.Width-2, 0), min(l.foot.Height, 1)}
	}
	r, _ := m.modeBox(l.here())
	if r.Height > 1 {
		return Rect{r.X, r.Y, r.Width - closeCells, r.Height}
	}
	return Rect{r.X + 2, r.Y, max(r.Width-searchFrame, 0), r.Height}
}

func (m *Model) searchGesture(g Gesture) {
	if m.mode.search == nil {
		return
	}
	took := false
	if r := m.searchField(m.layout()); r.Height > 1 {
		took = m.searchBoxGesture(m.mode.search, r, g)
	} else {
		took = LineGesture(m.mode.search, g, 0, m.method.StringWidth)
	}
	if took {
		m.relayout()
	}
}

// drawSearch draws the text of the search in copy mode and returns its cursor.
func (m *Model) drawSearch(c *canvas, l layout) *tea.Cursor {
	r := m.searchField(l)
	if r.Width == 0 || r.Height == 0 {
		return nil
	}
	if r.Height > 1 {
		hint := "search down"
		if m.mode.backward {
			hint = "search up"
		}
		return m.drawSearchBox(c, r, m.mode.search, hint, true)
	}
	return tea.NewCursor(r.X+m.drawInput(c, r, m.mode.search, look.Current().Mode, true), r.Y)
}
