package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// layout is where the parts of the screen are. An empty Rect is a part that
// does not show.
type layout struct {
	menu   Rect // the row over everything with what is about all of Crew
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
	dock   []dockBox
	cuts   []dockLine // between its columns
	fold   Rect       // the button at its bottom that collapses it
	// covered says that a view shows in place of the groups, of which only one row with all tabs is left.
	covered bool
	// files are the panes of the Files window, which then shows in place of all that is of a space, filesLine is the line
	// between two of them, and ways the row above in the narrow view, with the places and the way back.
	files           []filesBox
	filesLine, ways Rect
}

// fullArrange splits a terminal for full screen. The status line stays, with the way back, even in a single row.
func fullArrange(width, height int) layout {
	foot := min(height, 1)
	return layout{panes: Rect{0, 0, width, height - foot}, status: Rect{0, height - foot, width, foot}}
}

// The lowest terminals that have a row left for the menu, and with it for the status line.
const (
	minMenuHeight   = 3
	minStatusHeight = 4
)

// wideArrange splits a terminal for the wide view. side is the width of the sidebar.
func wideArrange(width, height, side int, status bool) layout {
	var l layout
	top, end := 0, height
	if height >= minMenuHeight {
		top, l.menu = 1, Rect{0, 0, width, 1}
	}
	if status && height >= minStatusHeight {
		end, l.status = height-1, Rect{0, height - 1, width, 1}
	}
	l.main, l.side = Rect{side, top, width - side, end - top}, Rect{0, top, side, end - top}
	l.row, l.panes = l.main, l.main
	l.row.Height = min(l.main.Height, 1)
	l.panes.Y, l.panes.Height = top+l.row.Height, l.main.Height-l.row.Height
	return l
}

// hasStatusLine reports that a status line shows now.
func (m *Model) hasStatusLine() bool {
	return m.full || m.side.statusLine() && m.height >= minStatusHeight
}

func (m *Model) layout() layout {
	var l layout
	switch {
	case m.full:
		l = fullArrange(m.width, m.height)
	case m.narrow():
		l = narrowArrange(m.width, m.height, m.leadsBack())
	default:
		l = wideArrange(m.width, m.height, m.sideWidth(), m.side.statusLine())
		l.giveDock(&m.side.Dock, m.dockRoom())
	}
	l.room = roomOf(l.panes)
	m.placeGroups(&l)
	l.clearFoot()
	m.placeDock(&l)
	if m.inFiles() {
		m.giveFiles(&l)
	}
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
		room := roomOf(narrowArrange(width, height, false).panes)
		room.OneTab = true
		return room
	}
	l := wideArrange(width, height, sideWidth(width, side), side.statusLine())
	l.giveDock(&side.Dock, side.Dock.room(l.main))
	return roomOf(l.panes)
}

func roomOf(r Rect) api.Size {
	return api.Size{Cols: max(r.Width, 1), Rows: max(r.Height, 1)}
}

// relayout follows a change of what shows where.
func (m *Model) relayout() {
	m.dirty = true
	m.followTour()
	m.checkRename()
	m.followNarrow()
	m.checkViews()
	m.checkPopup()
	m.checkPrompts()
	m.checkMode()
	m.checkFloat()
	m.followAlways()
	m.followPromptView()
	look.Narrow = m.narrow()
	l := m.layout()
	m.checkViewDrag(l)
	m.followAreas(l)
	room := l.room
	room.Cell, room.OneTab = m.cell.size, m.narrow()
	if m.width > 0 && room != m.room && !m.readsForView() {
		m.room = room
		m.sendRoom()
	}
	m.tellInsets()
	m.followSide(l)
	m.placeSurfaces()
}
