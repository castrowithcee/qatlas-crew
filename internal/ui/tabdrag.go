// Where a dragged tab goes and the mark that shows it follow herdr
// (src/client/shell/mouse.rs and tabs.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// tabDrop is where a dragged tab would go: before the tab of index, or at the
// end, marked at x, y of the screen. It counts the tabs of the group.
type tabDrop struct{ index, x, y int }

// shownTab is a tab of a row with the columns it takes on the screen.
type shownTab struct{ index, from, to int }

// shownTabs lists the tabs in the row of a group and the columns of its arrows,
// -1 where the row does not overflow.
func (m *Model) shownTabs(g group, all []*state.Tab) (tabs []shownTab, prev, next int) {
	prev, next = -1, -1
	for _, it := range m.bar(g) {
		from := g.row.X + it.x
		switch it.target.kind {
		case onPrev:
			prev = from + it.w
		case onNext:
			next = from
		case onTab, onClose, onRename:
			i := slices.IndexFunc(all, func(t *state.Tab) bool { return t.ID == it.target.id })
			if n := len(tabs); n > 0 && tabs[n-1].index == i {
				tabs[n-1].to = from + it.w
			} else {
				tabs = append(tabs, shownTab{i, from, from + it.w})
			}
		}
	}
	return tabs, prev, next
}

// tabSlot returns where a tab of a group dropped at x, y would go, nil outside
// its row.
func (m *Model) tabSlot(stack state.ID, x, y int) *tabDrop {
	sp, l := m.space(), m.layout()
	g := l.group(stack)
	if sp == nil || g == nil || g.row.Height == 0 || y != g.row.Y || slices.ContainsFunc(l.groups, func(o group) bool {
		return o.id != stack && o.row.contains(x, y)
	}) {
		return nil
	}
	all := sp.StackTabs(stack)
	tabs, prev, next := m.shownTabs(*g, all)
	if len(tabs) == 0 {
		return nil
	}
	index := dropIndex(tabs, x, prev, next, len(all))
	first, last := tabs[0], tabs[len(tabs)-1]
	col := last.to
	switch at := slices.IndexFunc(tabs, func(t shownTab) bool { return t.index == index }); {
	case index == 0 && first.index > 0:
		col = prev
	case at == 0:
		col = first.from
	case at > 0:
		col = tabs[at].from - 1
	case index >= len(all) && last.index+1 < len(all):
		col = next - 1
	}
	return &tabDrop{index, min(col, g.row.X+g.row.Width-1), y}
}

// dropIndex is the gap between count tabs that x is closest to. An arrow of an
// overflowing row stands for that end of all tabs.
func dropIndex(tabs []shownTab, x, prev, next, count int) int {
	first, last := tabs[0], tabs[len(tabs)-1]
	switch {
	case prev >= 0 && x < prev:
		return 0
	case next >= 0 && x >= next:
		return count
	case x <= first.from:
		return first.index
	}
	for _, t := range tabs {
		switch {
		case x < t.from+(t.to-t.from)/2:
			return t.index
		case x < t.to:
			return t.index + 1
		}
	}
	return last.index + 1
}

// moveTab puts a tab into the gap before the tab of index in its group.
func (m *Model) moveTab(id state.ID, index int) {
	sp, t := m.tab(id)
	if t == nil {
		return
	}
	tabs, from := sp.StackTabs(t.Stack), slices.Index(sp.Tabs, t)
	if index < len(tabs) {
		index = slices.Index(sp.Tabs, tabs[index])
	} else {
		index = slices.Index(sp.Tabs, tabs[len(tabs)-1]) + 1
	}
	if index > from {
		index-- // it leaves its place first
	}
	if index != from {
		m.client.Act(api.MethodTabMove, api.TabMove{ID: id, Space: sp.ID, Index: index})
	}
}

// drawTabDrop marks where the dragged tab would go.
func (m *Model) drawTabDrop(c *canvas) {
	if m.tabDrop != nil {
		c.SetCell(m.tabDrop.x, m.tabDrop.y, &uv.Cell{Content: "│", Width: 1, Style: look.Current().Focus})
	}
}
