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
// end, marked in column x of the screen.
type tabDrop struct{ index, x int }

// shownTab is a tab of the row with the columns it takes on the screen.
type shownTab struct{ index, from, to int }

// shownTabs lists the tabs in the row and the columns of its arrows, -1 where
// the row does not overflow.
func (m *Model) shownTabs() (tabs []shownTab, prev, next int) {
	row := m.layout().row
	prev, next = -1, -1
	sp := m.space()
	for _, it := range m.bar(row.Width) {
		from := row.X + it.x
		switch it.target.kind {
		case onPrev:
			prev = from + it.w
		case onNext:
			next = from
		case onTab, onClose, onRename:
			i := slices.IndexFunc(sp.Tabs, func(t *state.Tab) bool { return t.ID == it.target.id })
			if n := len(tabs); n > 0 && tabs[n-1].index == i {
				tabs[n-1].to = from + it.w
			} else {
				tabs = append(tabs, shownTab{i, from, from + it.w})
			}
		}
	}
	return tabs, prev, next
}

// tabSlot returns where a tab dropped at x, y would go, nil outside the row.
func (m *Model) tabSlot(x, y int) *tabDrop {
	row := m.layout().row
	sp := m.space()
	if sp == nil || row.Height == 0 || y != row.Y {
		return nil
	}
	tabs, prev, next := m.shownTabs()
	if len(tabs) == 0 {
		return nil
	}
	index := dropIndex(tabs, x, prev, next, len(sp.Tabs))
	first, last := tabs[0], tabs[len(tabs)-1]
	col := last.to
	switch at := slices.IndexFunc(tabs, func(t shownTab) bool { return t.index == index }); {
	case index == 0 && first.index > 0:
		col = prev
	case at == 0:
		col = first.from
	case at > 0:
		col = tabs[at].from - 1
	case index >= len(sp.Tabs) && last.index+1 < len(sp.Tabs):
		col = next - 1
	}
	return &tabDrop{index, min(col, row.X+row.Width-1)}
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

// moveTab puts a tab into the gap before the tab of index.
func (m *Model) moveTab(id state.ID, index int) {
	sp, t := m.tab(id)
	if t == nil {
		return
	}
	from := slices.Index(sp.Tabs, t)
	if index > from {
		index-- // it leaves its place first
	}
	if index != from {
		m.client.Act(api.MethodTabMove, api.TabMove{ID: id, Space: sp.ID, Index: index})
	}
}

// drawTabDrop marks where the dragged tab would go.
func (m *Model) drawTabDrop(c *canvas, row Rect) {
	if m.tabDrop != nil {
		c.SetCell(m.tabDrop.x, row.Y, &uv.Cell{Content: "│", Width: 1, Style: look.Current().Focus})
	}
}
