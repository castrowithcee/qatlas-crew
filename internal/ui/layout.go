package ui

import "github.com/castrowithcee/qatlas-crew/internal/api"

// layout is where the parts of the screen are. An empty Rect is a part that
// does not show. Something left of the terminals would take its width here.
type layout struct {
	row     Rect // the tabs and the areas
	panes   Rect // the room the server lays the panes out in
	divider Rect // between the panes and an area beside them
	area    Rect // equal to panes if the area covers them
}

// arrange splits a terminal. beside is the width of an area beside the panes,
// 0 if it covers them, and open says whether there is an area at all.
func arrange(width, height int, full, open bool, beside int) layout {
	if full {
		return layout{panes: Rect{0, 0, width, height}}
	}
	l := layout{row: Rect{0, 0, width, min(height, 1)}, panes: Rect{0, 1, width, max(height-1, 0)}}
	switch {
	case !open:
	case beside == 0:
		l.area = l.panes
	default:
		l.panes.Width = width - beside - 1
		l.divider = Rect{l.panes.Width, 1, 1, l.panes.Height}
		l.area = Rect{width - beside, 1, beside, l.panes.Height}
	}
	return l
}

func (m *Model) layout() layout {
	return arrange(m.width, m.height, m.full, m.shownArea() != nil, m.besideWidth())
}

// PaneRoom is the room for panes in a terminal of the given size. The server
// lays the panes out in it.
func PaneRoom(width, height int) api.Size {
	return roomOf(arrange(width, height, false, false, 0))
}

func roomOf(l layout) api.Size {
	return api.Size{Cols: max(l.panes.Width, 1), Rows: max(l.panes.Height, 1)}
}

// relayout follows a change of what shows where.
func (m *Model) relayout() {
	m.dirty = true
	m.checkRename()
	m.checkArea()
	if room := roomOf(m.layout()); m.width > 0 && room != m.room {
		m.room = room
		m.client.SendLatest("size", api.MethodClientResize, room)
	}
	m.placeSurfaces()
}
