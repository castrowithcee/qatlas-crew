package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Hoverer is an area with things to click. HoverAt returns the one at x, y of the area as it was drawn last, so that
// it can be shown under the mouse pointer. It is false where a click would do nothing.
type Hoverer interface {
	HoverAt(x, y int) (Rect, bool)
}

// HoverTarget is the scroll bar of bars, else the part of targets, that a click at x, y acts on. A bare zone, such as
// the text of a viewer or editor, is none.
func HoverTarget(targets []tui.Target, bars []Bar, x, y int) (Rect, bool) {
	if i := barAt(bars, x, y); i >= 0 {
		return Rect{bars[i].X, bars[i].Y, 1, bars[i].Height}, true
	}
	t, ok := TargetAt(targets, x, y)
	return Rect(t.Rect), ok
}

// TargetAt is the topmost of targets that a click at x, y acts on.
func TargetAt(targets []tui.Target, x, y int) (tui.Target, bool) {
	for i := len(targets) - 1; i >= 0; i-- {
		t := targets[i]
		if (t.Item != "" || t.Action != "") && Rect(t.Rect).contains(x, y) {
			return t, true
		}
	}
	return tui.Target{}, false
}

// pointer is where the mouse is with no button dragging.
type pointer struct {
	on   bool
	x, y int
}

// hot is what shows under the pointer: a part of the surface it belongs to.
type hot struct {
	surface string
	at      Rect
}

// followPointer notes where the pointer went. The screen is drawn again only if it reached another target.
func (m *Model) followPointer(ev Event) {
	m.pointer = pointer{on: ev.Kind != Motion || ev.Button == None, x: ev.X, y: ev.Y}
	if m.hotNow() != m.hot {
		m.dirty = true
	}
}

// hotNow is what the pointer is on.
func (m *Model) hotNow() hot {
	p := m.pointer
	if !p.on {
		return hot{}
	}
	s, ok := m.router.at(p.x, p.y)
	t, known := m.targets[s.ID]
	if !ok || !known {
		return hot{}
	}
	var at Rect
	switch t.kind {
	case onAreaBody:
		at, ok = m.areaHot(t, s.Rect, p.x, p.y)
	case onPrompt:
		at, ok = promptHot(t.prompt, p.x, p.y)
	default:
		at, ok = s.Rect, m.clickable(s.ID, t)
	}
	if !ok {
		return hot{}
	}
	return hot{s.ID, at}
}

// clickable reports that a click on the surface of t does something. Panes, what only holds off clicks and what is
// only dragged are not.
func (m *Model) clickable(id string, t target) bool {
	switch t.kind {
	case onTour:
		return t.action != ""
	case onRow, onFrame, onScreen, onBorder, onDockEdge, onDockCut, onSpaces, onAgents, onPlaces, onFilesPane, onFilesLine, onListHead, onFloat, onFloatAway:
		return false
	case onPopup:
		return strings.HasPrefix(id, "scroll:")
	case onOutside: // also the buttons that close a window
		return id != "outside"
	case onAway:
		return id != "away"
	case onPicker, onModeKey:
		return t.action != ""
	case onItem:
		f, form := m.pop.(*createForm)
		return id != "listaway" && (!form || !f.busy)
	}
	return true
}

func (m *Model) areaHot(t target, area Rect, x, y int) (Rect, bool) {
	of := m.areaAt(t)
	if of == nil {
		return Rect{}, false
	}
	a, ok := of.Area.(Hoverer)
	if !ok {
		return Rect{}, false
	}
	r, ok := a.HoverAt(x-area.X, y-area.Y)
	r.X, r.Y = r.X+area.X, r.Y+area.Y
	return r, ok
}

// promptHot is the close sign or the button of the prompt window at x, y.
func promptHot(w *promptWindow, x, y int) (Rect, bool) {
	if r := w.closeSign; r.contains(x, y) {
		return r, true
	}
	return HoverTarget(w.targets, nil, x, y)
}

// drawHover shows what is under the pointer, where nothing lies over it.
func (m *Model) drawHover(c *canvas) {
	m.hot = m.hotNow()
	r, t := m.hot.at, look.Current()
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			cell := c.CellAt(x, y)
			if s, ok := m.router.at(x, y); cell == nil || cell.Width == 0 || !ok || s.ID != m.hot.surface {
				continue
			}
			lit := *cell
			lit.Style = t.Hovered(lit.Style, c.reduce)
			c.Buffer.SetCell(x, y, &lit)
		}
	}
}
