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

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/client"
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
	gapFrom = 45
	// gripWidth is what a row between groups keeps free to drag it by.
	gripWidth = 2
)

// barItem is a piece of the row of a group.
type barItem struct {
	id     string // of its surface
	target target
	x, w   int
	text   string
	style  uv.Style
	count  string // at the end of the label, in a color of its own
	tools  string // the drawn toolbar, at its first action
	icon   bool   // text has one
	status int    // the column of the sign of statusSign in text, 0 without
}

// rowScroll is how far the row of a group is scrolled.
type rowScroll struct {
	first int      // the first tab it shows
	seen  sideSeen // the tab and room it was last scrolled to
}

// bar is the row of a group: its tabs and what adds to them on the left, for the group at the upper right the toolbar
// on the right. The toolbar keeps its room however many tabs there are.
func (m *Model) bar(g group) []barItem {
	width := g.row.Width
	if width <= 0 {
		return nil
	}
	gap := barGap(width)
	if g.last {
		gap = barGap(g.tools)
	}
	var out []barItem
	left := 0
	if g.first && m.side.Hidden && m.side.gone() && !m.full && m.width > max(narrowWidth, m.side.narrowLimit()) {
		show := m.barButton("sidetoggle", showLabel, target{kind: onSideToggle})
		out, left = []barItem{show}, show.w+gap
		width = max(width-left, 0)
	}
	var right []barItem
	room := width
	if g.last {
		var taken int
		right, taken = m.toolbar(g, left)
		room = max(width-taken, 0)
	}
	end := room
	if g.last {
		room = min(room-gap, g.tabs-left)
	} else if g.isLine() {
		room -= gripWidth
	}
	for _, it := range m.tabItems(g, room, gap) {
		it.x += left
		out = append(out, it)
	}
	for _, it := range right {
		it.x += left + end
		out = append(out, it)
	}
	return clipped(out, g.row.Width) // a neighbor may begin where this row ends
}

// clipped are the items as far as they are in a row of width cells.
func clipped(items []barItem, width int) []barItem {
	kept := items[:0]
	for _, it := range items {
		if it.w = min(it.w, width-it.x); it.w > 0 {
			kept = append(kept, it)
		}
	}
	return kept
}

// toolbar is that of the row of g behind left columns. Over a view it is as in the row of the group at the upper right,
// so that no button moves.
func (m *Model) toolbar(g group, left int) ([]barItem, int) {
	if g.corner != nil {
		if g = *g.corner; !g.first {
			left = 0
		}
	}
	gap := barGap(g.tools)
	need, least := m.tabNeed(g, gap)
	return m.toolItems(max(g.tools-left, 0), gap, need, least)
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

// TabName is the name of a tab of a machine. One without is called by its position, by the space of the pane it
// mirrors, or by what it shows and for which folder or worktree.
func TabName(c *client.Client, sp *state.Space, t *state.Tab) string {
	if t.Name != "" || t.Terminal() != "" {
		return clean(c.TabName(sp, t), false)
	}
	if t.Kind == state.KindFile {
		name, where := fileTabName(sp, t)
		return name + where
	}
	return kindTitle(t.Kind) + folderSuffix(sp, t)
}

// folderSuffix names the worktree or the other folder that a tab is about, "" for the folder of the space.
func folderSuffix(sp *state.Space, t *state.Tab) (out string) {
	if g := groupOf(sp, t); g != nil {
		out = " · " + clean(g.Name, false)
	}
	if t.Away {
		out += " · " + clean(look.BaseName(t.Dir), false)
	}
	return out
}

func (m *Model) tabLabel(sp *state.Space, t *state.Tab) string {
	if t.Name == "" && t.Kind == state.KindFile {
		name, where := fileTabName(sp, t)
		return m.method.Truncate(name, maxTabName, "…") + m.method.Truncate(where, maxTabName, "…")
	}
	return m.method.Truncate(m.tabName(m.client.Client, sp, t), maxTabName, "…")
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

// tabWindow is window for the tabs of a group. It follows the shown tab only
// when that, the room or the name being edited calls for it, so that the arrows
// can move the row away from it.
func (m *Model) tabWindow(all tabWidths, g group, room int) (lo, hi int) {
	at, seen := m.rows[g.id], sideSeen{g.tab.ID, room}
	editing := m.rename != nil && slices.ContainsFunc(all.tabs, func(t *state.Tab) bool { return t.ID == m.rename.tab })
	lo, hi = window(all.each, at.first, slices.IndexFunc(all.tabs, func(t *state.Tab) bool { return t.ID == g.tab.ID }), room,
		seen != at.seen || editing)
	m.rows[g.id] = rowScroll{lo, seen}
	return lo, hi
}

// splitLabels are the button that splits a group with and without its name.
func (m *Model) splitLabels() (long, short string) {
	long = " " + look.Labeled(m.iconStyles(), "Split") + " "
	if icon := m.iconStyles().Icon(look.IconSplit); icon != "" {
		return long, " " + icon + " "
	}
	return long, long
}

// splitLabel is that of the button in the row of g, which has room for it. Over a view there is nothing to split.
func (m *Model) splitLabel(g group, room int) string {
	if g.corner != nil {
		return ""
	}
	long, short := m.splitLabels()
	if m.method.StringWidth(long) > room {
		return short
	}
	return long
}

// tabNeed is the room the tabs of a group and what follows them ask for, up to the toolbar, and the least that keeps
// the active tab and all buttons in reach.
func (m *Model) tabNeed(g group, gap int) (need, least int) {
	sp := m.space()
	if sp == nil || g.tab == nil {
		return 0, 0
	}
	need = m.tabWidths(sp, g, gap).total + gap
	least = tabExtra + closeWidth + 1 + gap + 2*(arrowWidth(gap)+gap) + gap
	if m.mouseSettings().Capture {
		_, short := m.splitLabels() // "Split" gives up its name before the toolbar does
		need += newWidth + gap + m.method.StringWidth(short)
		least = min(least+newWidth+gap+m.method.StringWidth(short), need)
	}
	return need, min(least, need)
}

// tabWidths are the widths of the tabs of a group, each with the gap behind it.
type tabWidths struct {
	tabs  []*state.Tab
	each  []int
	total int
}

func (m *Model) tabWidths(sp *state.Space, g group, gap int) tabWidths {
	w := tabWidths{tabs: sp.StackTabs(g.id)}
	if g.corner != nil {
		w.tabs = sp.Tabs
	}
	for _, t := range w.tabs {
		w.each = append(w.each, m.tabWidth(sp, t, m.closes(g, t))+gap)
		w.total += w.each[len(w.each)-1]
	}
	return w
}

// arrowWidth is that of an arrow of an overflowing row, which has a blank on both sides where there is room.
func arrowWidth(gap int) int { return 2 + gap }

// rowItems collects the pieces of a row from the left to the right.
type rowItems struct {
	stack state.ID
	gap   int
	x     int
	list  []barItem
}

func (r *rowItems) add(id, text string, w int, t target, style uv.Style) {
	t.stack = r.stack
	r.list = append(r.list, barItem{id: id, target: t, x: r.x, w: w, text: text, style: style})
	r.x += w
}

// button adds a button that every group has, and the gap behind it.
func (r *rowItems) button(id, text string, w int, kind targetKind) {
	r.add(id+":"+string(r.stack), text, w, target{kind: kind}, look.Current().Button)
	r.x += r.gap
}

// tabItems lays out the tabs of a group in width cells, then the buttons for a new tab and a new group. With
// mouse_capture off the row has no buttons and no arrows.
func (m *Model) tabItems(g group, width, gap int) []barItem {
	sp := m.space()
	if sp == nil || g.tab == nil {
		return nil
	}
	all, controls := m.tabWidths(sp, g, gap), m.mouseSettings().Capture
	split, room := "", width
	if controls {
		split = m.splitLabel(g, width-all.total-newWidth-gap)
		room -= newWidth + gap + m.method.StringWidth(split)
	}
	lo, hi, arrow := 0, len(all.tabs)-1, arrowWidth(gap)
	overflow := all.total > room
	arrows := overflow && controls && room-2*(arrow+gap) > tabExtra
	if arrows {
		room -= 2 * (arrow + gap)
	}
	if overflow {
		lo, hi = m.tabWindow(all, g, room)
	} else {
		delete(m.rows, g.id)
	}
	row := &rowItems{stack: g.id, gap: gap}
	if arrows {
		row.button("prev", m.pad(strings.Repeat(" ", gap)+"‹", arrow), arrow, onPrev)
	}
	for i := lo; i <= hi; i++ {
		m.addTab(row, g, all.tabs[i], min(all.each[i]-gap, max(room-gap, tabExtra+1)))
	}
	if arrows {
		row.button("next", m.pad(" ›", arrow), arrow, onNext)
	}
	if controls {
		row.button("new", " + ", newWidth, onNewTab)
	}
	if split != "" {
		row.button("splitpane", split, m.method.StringWidth(split), onSplitButton)
		row.list[len(row.list)-1].icon = true
	}
	return row.list
}

// closes reports whether a tab has the close sign in the row of g. Over a view the tabs only lead back.
func (m *Model) closes(g group, t *state.Tab) bool {
	sign := m.tabSettings().CloseSign
	return g.corner == nil && (sign == config.CloseSignEvery || t.ID == g.tab.ID && sign == config.CloseSignActive)
}

func (m *Model) tabWidth(sp *state.Space, t *state.Tab, closes bool) int {
	var w int
	if m.rename != nil && m.rename.tab == t.ID {
		w = m.method.StringWidth(m.rename.String()) + tabExtra + closeWidth
	} else {
		w = m.method.StringWidth(m.tabIcon(t)+m.statusSign(t)+m.tabLabel(sp, t)) + tabExtra
		if closes {
			w += closeWidth
		}
	}
	return max(w, m.tabSettings().MinWidth)
}

// addTab adds a tab of w cells and the gap behind it: its name in the middle and the close sign, or
// its name as the user types it. The accent is for the active group alone.
func (m *Model) addTab(row *rowItems, g group, t *state.Tab, w int) {
	style, active := look.Current().Button, t.ID == g.tab.ID && g.corner == nil
	switch {
	case active && g.keys:
		style = look.Current().ButtonAccent
	case active:
		style = look.Current().Selected
	}
	defer func() { row.x += row.gap }()
	id := string(t.ID)
	if m.rename != nil && m.rename.tab == t.ID {
		row.add("tab:"+id, m.pad("", w), w, target{kind: onRename, id: t.ID}, style)
		return
	}
	closes := m.closes(g, t) && w > tabExtra+closeWidth
	if closes {
		w -= closeWidth
	}
	icon, name := m.tabIcon(t), m.statusSign(t)+m.tabLabel(m.space(), t)
	if t.Terminal() != "" && m.method.StringWidth(icon+name) > w-tabExtra {
		icon = "" // the name says more than the icon that most tabs have
	}
	name = icon + name
	name = m.method.Truncate(name, w-tabExtra, "…")
	before := (w - m.method.StringWidth(name)) / 2
	row.add("tab:"+id, m.pad(strings.Repeat(" ", before)+name, w), w, target{kind: onTab, id: t.ID}, style)
	it := &row.list[len(row.list)-1]
	if it.icon = true; m.statusSign(t) != "" {
		it.status = before + m.method.StringWidth(icon)
	}
	if closes {
		row.add("close:"+id, "× ", closeWidth, target{kind: onClose, id: t.ID}, style)
	}
}

// pad fills text with blanks to w cells.
func (m *Model) pad(text string, w int) string {
	for n := m.method.StringWidth(text); n < w; n++ {
		text += " "
	}
	return text
}

// drawRow draws the row of a group. It returns the column behind its tabs and
// their buttons, and the cursor of a name being edited.
func (m *Model) drawRow(c *canvas, g group) (end int, field *tea.Cursor) {
	end = g.row.X
	for _, it := range m.bar(g) {
		at := Rect{g.row.X + it.x, g.row.Y, it.w, 1}
		c.text(at.X, at.Y, at.Width, it.text, it.style)
		if it.tools != "" {
			at.Width = g.row.Width - it.x
			drawStyled(c, at, it.tools)
		}
		if it.tools != "" || it.icon {
			m.markIcons(c, at, look.IconNames()...)
		}
		if it.status > 0 && it.status < it.w-1 {
			m.tintStatus(c, at.X+it.status, at.Y, it.target.id)
		}
		if it.count != "" {
			c.tint(at.X+it.w-1-len(it.count), at.Y, len(it.count), look.Current().Working)
		}
		if it.target.kind == onRename {
			x := at.X + 1 + m.drawInput(c, Rect{at.X + 1, at.Y, it.w - 2, 1}, &m.rename.Line, it.style, true)
			field = tea.NewCursor(x, at.Y)
		}
		end = at.X + it.w
	}
	return end, field
}
