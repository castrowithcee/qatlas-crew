package ui

import (
	"reflect"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// viewScene is what a view was taken from. The drag ends with any change of it, for the places are no longer those the
// user saw.
type viewScene struct {
	width, height int
	space         state.ID
	dock          []dockBox
}

func (m *Model) viewScene(l layout) viewScene {
	at := viewScene{width: m.width, height: m.height, dock: l.dock}
	if sp := m.space(); sp != nil {
		at.space = sp.ID
	}
	return at
}

// checkViewDrag abandons the drag of a view whose surroundings have changed.
func (m *Model) checkViewDrag(l layout) {
	if m.aim != nil && m.aim.view != "" && !reflect.DeepEqual(m.aim.among, m.viewScene(l)) {
		m.cancelDrag()
	}
}

// dragView follows a dragged tab of the second sidebar: into the row of a group there, or over tiles.
func (m *Model) dragView(kind state.Kind, x, y int) {
	l := m.layout()
	aim := tabAim{view: kind, among: m.viewScene(l)}
	if m.aim != nil {
		aim = *m.aim
	}
	aim.x, aim.y = x, y
	for _, b := range l.dock {
		if r := b.row; slices.Contains(b.Views, kind) && (y < r.Y-1 || y > r.Y+1 || x < r.X-1 || x > r.X+r.Width) {
			aim.left = true
		}
	}
	m.aim, m.dirty = &aim, true
	_, m.tabDrop = m.viewSlot(x, y)
}

// dropView puts the dragged view where it is, if that is a place for it.
func (m *Model) dropView(kind state.Kind) {
	x, y := m.aim.x, m.aim.y
	change, _ := m.viewSlot(x, y)
	if change == nil {
		change = m.viewPlaces(x, y).change
	}
	m.endTabDrag()
	if change != nil {
		m.changeDock(kind, change)
	}
}

// viewSlot is the place in the row of a group of views at x, y for the dragged one, with its mark. It is nil outside,
// where nothing would change, and where the views have no room beside each other or one covers the groups.
func (m *Model) viewSlot(x, y int) (change func(*Dock) bool, mark *tabDrop) {
	l := m.layout()
	if !m.side.Dock.fits(l.dockAt) {
		return nil, nil
	}
	for _, b := range l.dock {
		if !b.row.contains(x, y) {
			continue
		}
		var tabs []shownTab
		for _, it := range m.dockItems(b) {
			switch from := b.row.X + it.x; it.target.kind {
			case onView:
				tabs = append(tabs, shownTab{len(tabs), from, from + it.w})
			case onViewClose:
				tabs[len(tabs)-1].to = from + it.w
			}
		}
		if len(tabs) == 0 {
			return nil, nil
		}
		mark = dropMark(b.row, tabs, -1, -1, len(b.Views), x, y)
		kind := m.aim.view
		change = func(d *Dock) bool { return d.insert(kind, b.Front, mark.index) }
		if m.shows(change) {
			return change, mark
		}
	}
	return nil, nil
}

// viewPlaces are the tiles for a dragged view.
type viewPlaces struct {
	room  Rect // which they cover
	zones []dropZone
	hit   dropZone
	// gives is the room that hit would give, and change what makes it, nil without a hit.
	gives  Rect
	change func(*Dock) bool
}

// viewPlaces are those at x, y: of the group of views there, or at the edges of the groups of tabs for the whole second
// sidebar. A view in full width has none.
func (m *Model) viewPlaces(x, y int) (at viewPlaces) {
	if !m.aim.left || m.large() {
		return at
	}
	l := m.layout()
	at.room = l.panes
	for _, b := range l.dock {
		switch {
		case !b.at.contains(x, y):
		case l.dockAt.Width > 0:
			return m.groupPlaces(l, b, x, y)
		default: // it covers the groups
			at.room = b.at
		}
	}
	if !at.room.contains(x, y) {
		return viewPlaces{}
	}
	at.zones = edgeZones(at.room, func(side dropSide) bool { return m.dockAt(edgeSides[side]).Width > 0 })
	if hit, ok := edgeAt(at.zones, at.room, x, y); ok {
		side := edgeSides[hit.side]
		at.hit, at.gives = hit, m.dockAt(side)
		at.change = func(d *Dock) bool { d.Side = side; return true }
	}
	return at
}

var edgeSides = map[dropSide]DockSide{dropLeft: DockLeft, dropRight: DockRight, dropUp: DockTop, dropDown: DockBottom}

// groupPlaces are the tiles over a group of views. Where all views show as tabs of one group for want of room, a side
// takes the dragged one out of the group it has when there is room.
func (m *Model) groupPlaces(l layout, b dockBox, x, y int) viewPlaces {
	kind, apart := m.aim.view, m.side.Dock.fits(l.dockAt)
	change := func(side dropSide) func(*Dock) bool {
		return func(d *Dock) bool {
			if apart {
				return d.place(kind, b.Front, side)
			}
			return d.shift(kind, side)
		}
	}
	at := viewPlaces{room: b.at, zones: dropZones(b.at, func(side dropSide) bool { return m.shows(change(side)) })}
	if hit, ok := zoneAt(at.zones, x, y); ok {
		room := b.at
		if hit.side == dropLeft || hit.side == dropRight { // a column of its own
			room.Y, room.Height = l.dockAt.Y+1, above(l.dockAt).Height-1
		}
		at.hit, at.gives, at.change = hit, dropRoom(room, hit.side), change(hit.side)
	}
	return at
}
