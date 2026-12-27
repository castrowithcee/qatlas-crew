// The overflow of the tabs follows herdr (src/client/shell/tabs.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.
//
// The kit's DocTabs is not used: it reads raw mouse messages, which only the
// router may do, has no button for a new tab and no name editing, and needs a
// theme and key table of its own.

package ui

import (
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	maxTabName = 24
	// tabExtra is what a tab takes beside its name, a blank on each side of it,
	// and closeWidth the close sign with its blank.
	tabExtra   = 2
	closeWidth = 2
	newWidth   = 3
	// gapFrom is the width from which the fills of neighbours are kept apart. A
	// narrower row needs every cell, also the outer blank of its arrows.
	gapFrom = 30
	// minTabRoom is what the areas leave to the tabs.
	minTabRoom = 12
)

// barItem is a piece of the tab row.
type barItem struct {
	id     string // of its surface
	target target
	x, w   int
	text   string
	style  uv.Style
	count  string // at the end of the label, in a color of its own
	tools  string // the drawn toolbar, at its first action
}

// bar is the tab row: the tabs of the space on the left, the toolbar on the
// right. The toolbar keeps its room however many tabs there are.
func (m *Model) bar(width int) []barItem {
	if width <= 0 {
		return nil
	}
	gap := barGap(width)
	var lead []barItem
	left := 0
	if m.side.Hidden && m.side.gone() && !m.full && m.width > max(narrowWidth, m.side.narrowLimit()) {
		show := m.barButton("sidetoggle", showLabel, target{kind: onSideToggle})
		lead, left = []barItem{show}, show.w+gap
		width = max(width-left, 0)
	}
	right, taken := m.toolItems(width, gap)
	room := max(width-taken, 0)
	out := m.tabItems(room, gap)
	for _, it := range right {
		it.x += room
		out = append(out, it)
	}
	for i := range out {
		out[i].x += left
	}
	return append(lead, out...)
}

func barGap(width int) int {
	if width < gapFrom {
		return 0
	}
	return 1
}

func (m *Model) barButton(id, text string, t target) barItem {
	return barItem{id: id, target: t, text: " " + text + " ", w: m.method.StringWidth(text) + 2, style: look.Current().Button}
}

// TabName is the name of a tab, its position if it has none.
func TabName(sp *state.Space, t *state.Tab) string {
	return clean(sp.TabName(t), false)
}

func (m *Model) tabLabel(sp *state.Space, t *state.Tab) string {
	label := m.method.Truncate(TabName(sp, t), maxTabName, "…")
	if t.Zoomed != "" {
		label += " Z"
	}
	return label
}

// window returns the first and last tab of a row too small for all. It starts at
// first, but never so late that room stays free behind the last tab, and with
// reveal so that the active one is in it.
func window(widths []int, first, active, room int, reveal bool) (lo, hi int) {
	sum := func(lo, hi int) (n int) {
		for _, w := range widths[lo : hi+1] {
			n += w
		}
		return n
	}
	end := len(widths) - 1
	lo = min(max(first, 0), end)
	if reveal {
		lo = min(lo, active)
		for lo < active && sum(lo, active) > room {
			lo++
		}
	}
	for lo > 0 && sum(lo-1, end) <= room {
		lo--
	}
	for hi = lo; hi < end && sum(lo, hi+1) <= room; hi++ {
	}
	return lo, hi
}

// tabWindow is window for the tabs of the row. It follows the shown tab only
// when that, the room or the name being edited calls for it, so that the arrows
// can move the row away from it.
func (m *Model) tabWindow(widths []int, sp *state.Space, current *state.Tab, room int) (lo, hi int) {
	seen := sideSeen{current.ID, room}
	reveal := seen != m.tabSeen || m.rename != nil
	m.tabSeen = seen
	return window(widths, m.tabFirst, slices.Index(sp.Tabs, current), room, reveal)
}

func (m *Model) tabItems(width, gap int) []barItem {
	sp, current := m.client.Tab()
	if sp == nil {
		return nil
	}
	widths := make([]int, len(sp.Tabs))
	total := 0
	for i, t := range sp.Tabs {
		widths[i] = m.tabWidth(sp, t, t == current) + gap
		total += widths[i]
	}
	arrowWidth, prev, next := 3, " ‹ ", " › "
	if gap == 0 {
		arrowWidth, prev, next = 2, "‹ ", " ›"
	}
	// With mouse_capture off the row has no button for a new tab and no arrows.
	controls, after := m.mouseSettings().Capture, newWidth
	if !controls {
		after = 0
	}
	room, lo, hi := width-after, 0, len(sp.Tabs)-1
	overflow := total > room
	if overflow {
		if controls {
			room -= 2 * (arrowWidth + gap)
		}
		lo, hi = m.tabWindow(widths, sp, current, room)
	} else {
		m.tabSeen = sideSeen{}
	}
	m.tabFirst = lo
	var out []barItem
	x := 0
	add := func(id, text string, w int, t target, style uv.Style) {
		out = append(out, barItem{id: id, target: t, x: x, w: w, text: text, style: style})
		x += w
	}
	button := look.Current().Button
	if overflow && controls {
		add("prev", prev, arrowWidth, target{kind: onPrev}, button)
		x += gap
	}
	for i := lo; i <= hi; i++ {
		m.addTab(add, sp, sp.Tabs[i], sp.Tabs[i] == current, min(widths[i]-gap, max(room-gap, tabExtra+closeWidth+1)))
		x += gap
	}
	if overflow && controls {
		add("next", next, arrowWidth, target{kind: onNext}, button)
		x += gap
	}
	if controls {
		add("new", " + ", newWidth, target{kind: onNewTab}, button)
	}
	return out
}

// closes reports whether a tab has the close sign.
func (m *Model) closes(active bool) bool {
	sign := m.tabSettings().CloseSign
	return sign == config.CloseSignEvery || active && sign == config.CloseSignActive
}

func (m *Model) tabWidth(sp *state.Space, t *state.Tab, active bool) int {
	var w int
	if m.rename != nil && m.rename.tab == t.ID {
		w = m.method.StringWidth(m.rename.String()) + tabExtra + closeWidth
	} else {
		w = m.method.StringWidth(m.tabLabel(sp, t)) + tabExtra
		if m.closes(active) {
			w += closeWidth
		}
	}
	return max(w, m.tabSettings().MinWidth)
}

// addTab adds a tab of w cells: its name in the middle and the close sign, or
// its name as the user types it.
func (m *Model) addTab(add func(string, string, int, target, uv.Style), sp *state.Space, t *state.Tab, active bool, w int) {
	style := look.Current().Button
	if active {
		style = look.Current().ButtonAccent
	}
	id := string(t.ID)
	if m.rename != nil && m.rename.tab == t.ID {
		add("tab:"+id, m.pad("", w), w, target{kind: onRename, id: t.ID}, style)
		return
	}
	closes := m.closes(active)
	if closes {
		w -= closeWidth
	}
	name := m.method.Truncate(m.tabLabel(sp, t), w-tabExtra, "…")
	before := (w - m.method.StringWidth(name)) / 2
	add("tab:"+id, m.pad(strings.Repeat(" ", before)+name, w), w, target{kind: onTab, id: t.ID}, style)
	if closes {
		add("close:"+id, "× ", closeWidth, target{kind: onClose, id: t.ID}, style)
	}
}

// pad fills text with blanks to w cells.
func (m *Model) pad(text string, w int) string {
	for n := m.method.StringWidth(text); n < w; n++ {
		text += " "
	}
	return text
}

// drawBar draws the tab row and returns the cursor of a name being edited.
func (m *Model) drawBar(c *canvas, l layout) (x int, editing bool) {
	for _, it := range m.bar(l.row.Width) {
		c.text(l.row.X+it.x, l.row.Y, min(it.w, l.row.Width-it.x), it.text, it.style)
		if it.tools != "" {
			at := Rect{l.row.X + it.x, l.row.Y, l.row.Width - it.x, 1}
			drawStyled(c, at, it.tools)
			m.markIcons(c, at, look.IconNames()...)
		}
		if it.count != "" {
			c.tint(l.row.X+it.x+it.w-1-len(it.count), l.row.Y, len(it.count), look.Current().Working)
		}
		if it.target.kind == onRename {
			x, editing = l.row.X+it.x+1, true
			x += m.drawInput(c, Rect{x, l.row.Y, it.w - 2, 1}, &m.rename.Line, it.style, true)
		}
	}
	m.drawTabDrop(c, l.row)
	return x, editing
}
