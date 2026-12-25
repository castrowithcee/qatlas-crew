package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// ColumnFiller is an area that at times needs all of the column beside the panes,
// for a file, an editor or a diff it shows of a space.
type ColumnFiller interface {
	Area
	NeedsColumn(space state.ID) bool
}

// minStack is the least rows of each of two stacked areas.
const minStack = 6

// stackRank is the order of two areas from top to bottom, by their titles.
var stackRank = map[string]int{"Git": 1, "Overview": 2, "Files": 3}

// areaPart is where an area on the screen is.
type areaPart struct {
	area int // 1 based
	at   Rect
}

func (m *Model) usable(i int) bool {
	sp := m.areaSpace()
	return sp != nil && m.areas.list[i-1].Available(sp)
}

func (m *Model) needsColumn(i int) bool {
	sp := m.areaSpace()
	a, ok := m.areas.list[i-1].(ColumnFiller)
	return ok && sp != nil && a.NeedsColumn(sp.ID)
}

// roomForTwo reports that two areas fit on top of each other beside the panes.
func (m *Model) roomForTwo() bool {
	if m.besideWidth() == 0 {
		return false
	}
	rows := wideArrange(m.width, m.height, false, m.sideWidth(), true, 0, m.side.statusLine()).panes.Height
	return rows >= 2*minStack+1
}

// paired reports that two areas are picked and there is room for both. One may
// still have all of the column for the time being.
func (m *Model) paired() bool {
	return m.areas.second != 0 && m.usable(m.areas.second) && m.roomForTwo()
}

// leadArea is the one of the picked areas that shows where only one can.
func (m *Model) leadArea() int {
	open, second := m.areas.open, m.areas.second
	if second == 0 || !m.usable(second) {
		return open
	}
	switch a, b := m.needsColumn(open), m.needsColumn(second); {
	case a != b && b, a == b && m.areas.key == second:
		return second
	}
	return open
}

// visibleAreas are the areas on the screen, 1 based, the upper one first.
func (m *Model) visibleAreas() []int {
	open, second := m.areas.open, m.areas.second
	if open == 0 || m.full || !m.usable(open) {
		return nil
	}
	if !m.paired() || m.needsColumn(open) || m.needsColumn(second) {
		return []int{m.leadArea()}
	}
	out := []int{open, second}
	slices.SortStableFunc(out, func(a, b int) int {
		return stackRank[m.areas.list[a-1].Title()] - stackRank[m.areas.list[b-1].Title()]
	})
	return out
}

// pickedAreas are those the tab row shows as open, also one the other hides for
// the time being.
func (m *Model) pickedAreas() []int {
	if on := m.visibleAreas(); len(on) == 0 || !m.paired() {
		return on
	}
	return []int{m.areas.open, m.areas.second}
}

// keyed is the area on the screen the keyboard is for, 0 if there is none.
func (m *Model) keyed() int {
	on := m.visibleAreas()
	switch {
	case len(on) == 0:
		return 0
	case slices.Contains(on, m.areas.key):
		return m.areas.key
	}
	return on[0]
}

// shownArea is the area of keyed, nil if there is none on the screen.
func (m *Model) shownArea() Area {
	if i := m.keyed(); i != 0 {
		return m.areas.list[i-1]
	}
	return nil
}

// pickArea is a click on the name of area i in the tab row.
func (m *Model) pickArea(i int) {
	switch {
	case !slices.Contains(m.pickedAreas(), i):
		m.openArea(i)
	case m.paired():
		if i == m.areas.open {
			m.areas.open = m.areas.second
		}
		m.areas.second, m.areas.key = 0, m.areas.open
		m.relayout()
	default:
		m.closeArea()
	}
}

// partner is the area "Two areas" adds: Files to Git and Git to the others, or
// whatever else there is. 0 if there is none.
func (m *Model) partner() int {
	want := "Git"
	if m.areas.open != 0 && m.areas.list[m.areas.open-1].Title() == want {
		want = "Files"
	}
	out := 0
	for _, i := range m.available() {
		switch {
		case i == m.areas.open:
		case m.areas.list[i-1].Title() == want:
			return i
		case out == 0:
			out = i
		}
	}
	return out
}

// oneArea drops the second area, keeping the one that leads.
func (m *Model) oneArea() {
	if m.areas.second != 0 {
		m.areas.open, m.areas.second = m.leadArea(), 0
		m.areas.key = m.areas.open
	}
}

func (m *Model) toggleStack() {
	if m.paired() {
		m.oneArea()
	} else {
		m.areas.second = m.partner()
	}
	m.relayout()
}

// stackAreas places the areas on the screen in the column of l.
func (m *Model) stackAreas(l *layout) {
	on, column := m.visibleAreas(), l.area
	if len(on) == 0 || column.Width <= 0 {
		return
	}
	if len(on) == 1 {
		l.parts = []areaPart{{on[0], column}}
		return
	}
	top := m.areas.split
	if top == 0 {
		top = (column.Height - 1) / 2
	}
	top = min(max(top, minStack), column.Height-1-minStack)
	l.split = Rect{column.X, column.Y + top, column.Width, 1}
	l.parts = []areaPart{
		{on[0], Rect{column.X, column.Y, column.Width, top}},
		{on[1], Rect{column.X, column.Y + top + 1, column.Width, column.Height - top - 1}},
	}
}

func (m *Model) placeAreas(l layout, add func(Surface, target)) {
	if len(l.parts) == 0 {
		return
	}
	add(Surface{ID: "divider", Rect: l.divider}, target{kind: onDivider})
	for _, p := range l.parts {
		id := "areabody" // of the area picked, so that a drag stays with its area
		if p.area != m.areas.open {
			id = "areabody2"
		}
		add(Surface{ID: id, Rect: p.at}, target{kind: onAreaBody, area: p.area})
	}
	if l.split.Height > 0 {
		add(Surface{ID: "areasplit", Rect: l.split}, target{kind: onAreaSplit})
	}
}

func (m *Model) areaGesture(t target, g Gesture) {
	switch {
	case t.kind == onAreaSplit:
		m.dragStacked(g)
	case slices.Contains(m.visibleAreas(), t.area):
		m.deliver(t.area, g)
		m.copyOnRelease(m.areas.list[t.area-1], g)
	}
}

func (m *Model) dragStacked(g Gesture) {
	if g.Button != Left || (g.Kind != DragStart && g.Kind != DragMove && g.Kind != DragEnd) {
		return
	}
	m.areas.split = max(g.Y-m.layout().area.Y, minStack)
	m.relayout()
}
