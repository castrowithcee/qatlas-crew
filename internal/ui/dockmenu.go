package ui

import (
	"cmp"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// viewMoves are the entries that move a view inside the second sidebar.
var viewMoves = []struct {
	label string
	side  dropSide
}{{"Move right", dropRight}, {"Move left", dropLeft}, {"Move up", dropUp}, {"Move down", dropDown}}

// dockSides are the entries that move the whole second sidebar.
var dockSides = []struct {
	label string
	side  DockSide
}{{"Sidebar right", DockRight}, {"Sidebar left", DockLeft}, {"Sidebar top", DockTop}, {"Sidebar bottom", DockBottom}}

// viewOptions is the button for the menu of a view.
func (m *Model) viewOptions(kind state.Kind) barItem {
	it := m.barButton("viewoptions:"+string(kind), cmp.Or(m.iconStyles().Icon(look.ActionIcon("Options")), "⋯"),
		target{kind: onViewOptions, action: string(kind), name: "Options", tip: "Arrange this view and the sidebar"})
	it.icon = true
	return it
}

// viewMenu brings a view to the front and opens its menu.
func (m *Model) viewMenu(kind state.Kind, x, y int) {
	m.openArea(kind)
	m.openMenu(x, y, func(m *Model) bool { return !m.viewShows(kind) }, m.viewEntries(kind))
}

// viewEntries are those of the menu of a view that shows, each only where it changes what is on the screen.
func (m *Model) viewEntries(kind state.Kind) (entries []entry) {
	if kind == kindPrompt {
		entries = m.promptViewEntries()
	} else if m.fitsBoth() {
		size := "Full width"
		if m.large() {
			size = withTerminal
		}
		entries = append(entries,
			entry{label: size, run: (*Model).toggleFullWidth, key: m.boundKey(actFullWidth, 0)}, sep)
	}
	if m.dockSize() > 0 {
		for _, to := range viewMoves {
			if m.shows(func(d *Dock) bool { return d.shift(kind, to.side) }) {
				entries = append(entries, entry{label: to.label, run: func(m *Model) { m.shiftView(kind, to.side) }})
			}
		}
		if len(m.layout().dock) > 1 {
			entries = append(entries, entry{label: "Show as tabs", run: func(m *Model) { m.joinViews(kind) }})
		}
		entries = append(entries, sep)
	}
	for _, to := range dockSides {
		if m.dockAt(to.side).Width > 0 {
			entries = append(entries, entry{label: to.label, run: func(m *Model) { m.putDock(to.side, kind) }})
		}
	}
	return append(entries, sep,
		entry{label: "Close", run: func(m *Model) { m.closeView(kind) }, key: m.boundKey("close_tab", 0)})
}

// shows reports that change would do something to the arrangement of the views, and that there is room to show that.
func (m *Model) shows(change func(*Dock) bool) bool {
	d := m.side.Dock.clone()
	if !change(&d) || d.sameViews(&m.side.Dock) {
		return false
	}
	main := m.mainRoom()
	size := d.size(main)
	return size > 0 && d.fits(d.inside(main, size))
}

// dockAt is the room the second sidebar would have at another side, empty where it has none or is already.
func (m *Model) dockAt(side DockSide) Rect {
	d, main := m.side.Dock, m.mainRoom()
	if d.Side == side {
		return Rect{}
	}
	d.Side = side
	size := d.size(main)
	if size == 0 {
		return Rect{}
	}
	return d.inside(main, size)
}

// shiftView moves a view one step to a side in the second sidebar.
func (m *Model) shiftView(kind state.Kind, side dropSide) {
	m.changeDock(kind, func(d *Dock) bool { return d.shift(kind, side) })
}

// joinViews makes all views the tabs of one group, with kind in front.
func (m *Model) joinViews(kind state.Kind) {
	m.changeDock(kind, func(d *Dock) bool { d.joinTabs(kind); return true })
}

// putDock moves the second sidebar to a side of the groups.
func (m *Model) putDock(side DockSide, kind state.Kind) {
	m.changeDock(kind, func(d *Dock) bool { d.Side = side; return true })
}

// changeDock changes where the views are and gives kind the keyboard, beside the groups. Another column makes a sidebar
// that was dragged as wide as it would be by itself.
func (m *Model) changeDock(kind state.Kind, change func(*Dock) bool) {
	d := &m.side.Dock
	before := len(d.Columns)
	if !change(d) {
		return
	}
	if len(d.Columns) > before && !d.flat() && d.Width > 0 {
		_, _, usual := d.span(m.mainRoom())
		d.Width = max(d.Width, usual)
	}
	m.side.save()
	m.dock.large = false
	m.openArea(kind)
	m.relayout()
}
