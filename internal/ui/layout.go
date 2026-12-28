package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// layout is where the parts of the screen are. An empty Rect is a part that
// does not show.
type layout struct {
	foot   Rect // of the narrow view, below the terminal
	side   Rect // spaces and agents
	row    Rect // the tabs of the groups at the top
	panes  Rect // where the groups show
	groups []group
	lines  []groupLine // between groups side by side
	status Rect        // the status line, under the whole width
}

// arrange splits a terminal. side is the width of the sidebar.
func arrange(width, height int, full bool, side int) layout {
	if full { // the status line stays, with the way back, even in a single row
		foot := min(height, 1)
		return layout{panes: Rect{0, 0, width, height - foot}, status: Rect{0, height - foot, width, foot}}
	}
	main := width - side
	return layout{
		side: Rect{0, 0, side, height}, row: Rect{side, 0, main, min(height, 1)},
		panes: Rect{side, 1, main, max(height-1, 0)},
	}
}

// minStatusHeight is the lowest terminal that has a row left for the status line.
const minStatusHeight = 3

// wideArrange is arrange for the wide view, with the status line under it if
// there is one. Full screen always has it.
func wideArrange(width, height int, full bool, side int, status bool) layout {
	if full || !status || height < minStatusHeight {
		return arrange(width, height, full, side)
	}
	l := arrange(width, height-1, false, side)
	l.status = Rect{0, height - 1, width, 1}
	return l
}

// hasStatusLine reports that a status line shows now.
func (m *Model) hasStatusLine() bool {
	return m.full || m.side.statusLine() && m.height >= minStatusHeight
}

func (m *Model) layout() layout {
	var l layout
	if m.narrow() {
		l = narrowArrange(m.width, m.height, m.full, m.leadsBack())
	} else {
		l = wideArrange(m.width, m.height, m.full, m.sideWidth(), m.side.statusLine())
	}
	m.placeGroups(&l)
	l.clearFoot()
	return l
}

// sideWidth is that of the sidebar, 0 if there is none.
func (m *Model) sideWidth() int {
	if m.full {
		return 0
	}
	return sideWidth(m.width, m.side.Sidebar)
}

// PaneRoom is the room for panes in a terminal of the given size, next to the
// sidebar. The server lays the panes out in it.
func PaneRoom(width, height int, side *Sidebar) api.Size {
	side.start()
	if width <= side.narrowLimit() {
		room := roomOf(narrowArrange(width, height, false, false).panes)
		room.OneTab = true
		return room
	}
	return roomOf(wideArrange(width, height, false, sideWidth(width, side), side.statusLine()).panes)
}

func roomOf(r Rect) api.Size {
	return api.Size{Cols: max(r.Width, 1), Rows: max(r.Height, 1)}
}

// relayout follows a change of what shows where.
func (m *Model) relayout() {
	m.dirty = true
	m.checkRename()
	m.followNarrow()
	m.checkPopup()
	m.checkPrompts()
	m.checkMode()
	m.checkFloat()
	m.followAlways()
	look.Narrow = m.narrow()
	l := m.layout()
	m.followAreas(l)
	room := roomOf(l.panes)
	room.Cell, room.OneTab = m.cell.size, m.narrow()
	if m.width > 0 && room != m.room {
		m.room = room
		m.sendRoom()
	}
	m.tellInsets()
	m.followSide(l)
	m.placeSurfaces()
}
