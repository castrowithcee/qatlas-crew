package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// layout is where the parts of the screen are. An empty Rect is a part that
// does not show.
type layout struct {
	main   Rect // all beside the sidebar and above the status line, in the wide view
	foot   Rect // of the narrow view, below the terminal
	side   Rect // spaces and agents
	row    Rect // the tabs of the groups at the top
	panes  Rect // where the groups show
	groups []group
	lines  []groupLine // between groups side by side
	status Rect        // the status line, under the whole width
	room   api.Size    // of the groups for the server, also while a view covers them
	dockAt Rect        // of the second sidebar, empty where it does not stand beside the groups
	edge   Rect        // the line between it and the groups if that is upright, else the row below is the line
	head   Rect        // the row for the toolbar above a second sidebar at the top
	dock   []dockBox
	cuts   []dockLine // between its columns
	// covered says that a view shows in place of the groups, of which only one row with all tabs is left.
	covered bool
}

// arrange splits a terminal. side is the width of the sidebar.
func arrange(width, height int, full bool, side int) layout {
	if full { // the status line stays, with the way back, even in a single row
		foot := min(height, 1)
		return layout{panes: Rect{0, 0, width, height - foot}, status: Rect{0, height - foot, width, foot}}
	}
	main := width - side
	return layout{
		main: Rect{side, 0, main, height},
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
		l.giveDock(&m.side.Dock, m.dockRoom())
	}
	l.room = roomOf(l.panes)
	m.placeGroups(&l)
	l.clearFoot()
	m.placeDock(&l)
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
// sidebars. The server lays the panes out in it.
func PaneRoom(width, height int, side *Sidebar) api.Size {
	side.start()
	if width <= side.narrowLimit() {
		room := roomOf(narrowArrange(width, height, false, false).panes)
		room.OneTab = true
		return room
	}
	l := wideArrange(width, height, false, sideWidth(width, side), side.statusLine())
	l.giveDock(&side.Dock, side.Dock.size(l.main))
	return roomOf(l.panes)
}

func roomOf(r Rect) api.Size {
	return api.Size{Cols: max(r.Width, 1), Rows: max(r.Height, 1)}
}

// relayout follows a change of what shows where.
func (m *Model) relayout() {
	m.dirty = true
	m.checkRename()
	m.followNarrow()
	m.checkViews()
	m.checkPopup()
	m.checkPrompts()
	m.checkMode()
	m.checkFloat()
	m.followAlways()
	look.Narrow = m.narrow()
	l := m.layout()
	m.checkViewDrag(l)
	m.followAreas(l)
	room := l.room
	room.Cell, room.OneTab = m.cell.size, m.narrow()
	if m.width > 0 && room != m.room {
		m.room = room
		m.sendRoom()
	}
	m.tellInsets()
	m.followSide(l)
	m.placeSurfaces()
}
