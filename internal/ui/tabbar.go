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
	"strconv"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	maxTabName = 24
	// tabExtra is what a tab takes beside its name: a blank on each side of it
	// and the close sign with its blank.
	tabExtra = 4
	newWidth = 3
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
}

// bar is the tab row: the tabs of the space on the left, the areas on the
// right. The areas keep their room however many tabs there are.
func (m *Model) bar(width int) []barItem {
	if width <= 0 {
		return nil
	}
	gap := barGap(width)
	right := m.rightItems(width-minTabRoom, gap)
	room := width
	for _, it := range right {
		room -= it.w + gap
	}
	room += gap // nothing follows the last one
	out := m.tabItems(max(room, 0), gap)
	x := max(room, 0)
	for _, it := range right {
		it.x, x = x, x+it.w+gap
		out = append(out, it)
	}
	return out
}

func barGap(width int) int {
	if width < gapFrom {
		return 0
	}
	return 1
}

// rightItems are the areas and the buttons behind them in at most room cells.
// Areas that do not fit are left out, and before them the way to the prompt.
func (m *Model) rightItems(room, gap int) []barItem {
	item := func(id, text string, t target, active bool) barItem {
		it := barItem{id: id, target: t, text: " " + text + " ", w: m.method.StringWidth(text) + 2}
		it.style = look.Current().Button
		if active {
			it.style = look.Current().ButtonAccent
		}
		return it
	}
	tail := []barItem{item("full", "⤢", target{kind: onFull}, false)}
	if m.shownArea() != nil {
		tail = slices.Insert(tail, 0, item("beside", "◫", target{kind: onBeside}, m.besideWidth() > 0))
	}
	if m.sideWidth() == 0 { // no sidebar to hold the menu
		tail = slices.Insert(tail, len(tail)-1, item("menu", "≡", target{kind: onMenu}, false))
	}
	for _, it := range tail {
		room -= it.w + gap
	}
	var out []barItem
	for _, i := range m.available() {
		title := m.method.Truncate(clean(m.areas.list[i-1].Title(), false), maxTabName, "…")
		it := item("area:"+strconv.Itoa(i), title, target{kind: onArea, area: i}, i == m.areas.open)
		if room -= it.w + gap; room >= 0 {
			out = append(out, it)
		}
	}
	if m.offersPrompt() {
		if it := item("prompt", "Edit prompt", target{kind: onEditPrompt}, false); room >= it.w+gap {
			out = append(out, it)
		}
	}
	return append(out, tail...)
}

// TabName is the name of a tab, its number if it has none.
func TabName(sp *state.Space, t *state.Tab) string {
	if t.Name != "" {
		return clean(t.Name, false)
	}
	return strconv.Itoa(slices.Index(sp.Tabs, t) + 1)
}

func (m *Model) tabLabel(sp *state.Space, t *state.Tab) string {
	label := m.method.Truncate(TabName(sp, t), maxTabName, "…")
	if t.Zoomed != "" {
		label += " Z"
	}
	return label
}

// window returns the first and last tab of a row too small for all, which has
// the active one in it and starts at first if it can.
func window(widths []int, first, active, room int) (lo, hi int) {
	sum := func(lo, hi int) (n int) {
		for _, w := range widths[lo : hi+1] {
			n += w
		}
		return n
	}
	lo = min(max(first, 0), active)
	for lo < active && sum(lo, active) > room {
		lo++
	}
	for hi = active; hi < len(widths)-1 && sum(lo, hi+1) <= room; hi++ {
	}
	for lo > 0 && sum(lo-1, hi) <= room {
		lo--
	}
	return lo, hi
}

func (m *Model) tabItems(width, gap int) []barItem {
	sp, current := m.client.Tab()
	if sp == nil {
		return nil
	}
	widths := make([]int, len(sp.Tabs))
	total := 0
	for i, t := range sp.Tabs {
		widths[i] = m.method.StringWidth(m.tabLabel(sp, t)) + tabExtra
		if m.rename != nil && m.rename.tab == t.ID {
			widths[i] = m.method.StringWidth(string(m.rename.text)) + tabExtra
		}
		widths[i] += gap
		total += widths[i]
	}
	arrowWidth, prev, next := 3, " ‹ ", " › "
	if gap == 0 {
		arrowWidth, prev, next = 2, "‹ ", " ›"
	}
	room, lo, hi := width-newWidth, 0, len(sp.Tabs)-1
	overflow := total > room
	if overflow {
		room -= 2 * (arrowWidth + gap)
		lo, hi = window(widths, m.tabFirst, slices.Index(sp.Tabs, current), room)
	}
	m.tabFirst = lo
	var out []barItem
	x := 0
	add := func(id, text string, w int, t target, style uv.Style) {
		out = append(out, barItem{id: id, target: t, x: x, w: w, text: text, style: style})
		x += w
	}
	button := look.Current().Button
	if overflow {
		add("prev", prev, arrowWidth, target{kind: onPrev}, button)
		x += gap
	}
	for i := lo; i <= hi; i++ {
		m.addTab(add, sp, sp.Tabs[i], sp.Tabs[i] == current, min(widths[i]-gap, max(room-gap, tabExtra+1)))
		x += gap
	}
	if overflow {
		add("next", next, arrowWidth, target{kind: onNext}, button)
		x += gap
	}
	add("new", " + ", newWidth, target{kind: onNewTab}, button)
	return out
}

// addTab adds a tab of w cells: its name and the close sign, or its name as
// the user types it.
func (m *Model) addTab(add func(string, string, int, target, uv.Style), sp *state.Space, t *state.Tab, active bool, w int) {
	style := look.Current().Button
	if active {
		style = look.Current().ButtonAccent
	}
	if m.tabOver == t.ID {
		style.Underline = uv.UnderlineSingle
	}
	id := string(t.ID)
	if m.rename != nil && m.rename.tab == t.ID {
		text, _ := m.rename.shown(m, w-2)
		add("tab:"+id, " "+m.pad(text, w-2)+" ", w, target{kind: onRename, id: t.ID}, style)
		return
	}
	name := m.method.Truncate(m.tabLabel(sp, t), w-tabExtra, "…")
	add("tab:"+id, " "+m.pad(name, w-tabExtra)+" ", w-2, target{kind: onTab, id: t.ID}, style)
	add("close:"+id, "× ", 2, target{kind: onClose, id: t.ID}, style)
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
		if it.target.kind == onRename {
			_, at := m.rename.shown(m, it.w-2)
			x, editing = l.row.X+it.x+1+at, true
		}
	}
	return x, editing
}
