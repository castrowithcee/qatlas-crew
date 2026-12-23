package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Pinned spaces come first in the session. A line separates them and their
// agents from the rest, and each group is ordered on its own.

const pinSign = "★"

// cutAt is the first of n entries that is not pinned below a pinned one, 0
// without both kinds.
func cutAt(n int, pinned func(int) bool) int {
	for i := 1; i < n; i++ {
		if pinned(i-1) && !pinned(i) {
			return i
		}
	}
	return 0
}

// newCutList is a side list with a row for a line above entry cut.
func newCutList(body Rect, heights []int, first, cut int) sideList {
	if cut > 0 {
		heights[cut]++
	}
	l := newSideList(body, heights, first)
	l.cut = cut
	return l
}

// cuts reports that the line shows above entry i, which needs a row besides it.
func (l sideList) cuts(i int) bool { return i > 0 && i == l.cut && l.height(i) > 1 }

// drawCut draws the line above entry i, whose own room is r.
func drawCut(c *canvas, l sideList, i int, r Rect) {
	if l.cuts(i) {
		c.rule(Rect{r.X, r.Y - 1, r.Width, 1}, look.Current().Quiet)
	}
}

// drawPin marks a pinned space at the right of its row, left of the fold mark,
// and returns the room that is left for the name.
func drawPin(c *canvas, r Rect, folds bool, on func(...span) []span) int {
	x := r.X + r.Width - 1
	if folds {
		x -= 2
	}
	c.line(x, r.Y, 1, on(span{pinSign, look.Current().Quiet})...)
	return x - r.X - 2
}

func pinnedFirst(a, b *state.Space) int {
	switch {
	case a.Pinned == b.Pinned:
		return 0
	case a.Pinned:
		return -1
	}
	return 1
}

// dropsBefore reports where a dragged space can go: before entry i, or at the
// end for i == len(entries). That is among the spaces pinned like it, and for
// a pinned one also right after the last of them.
func (m *Model) dropsBefore(dragged state.ID, entries []sideEntry) func(int) bool {
	sp := m.spaceByID(dragged)
	pinned := sp != nil && sp.Pinned
	cut := cutAt(len(entries), func(i int) bool { return entries[i].space.Pinned })
	return func(i int) bool {
		if i == len(entries) {
			return !pinned || entries[i-1].space.Pinned
		}
		return entries[i].group == nil && (entries[i].space.Pinned == pinned || pinned && i == cut)
	}
}

// cutItem is the line between the pinned entries of the switcher and the rest.
func cutItem() switchItem { return switchItem{spans: []span{{"  ", look.Current().Quiet}}} }

func (m *Model) pinEntry(sp *state.Space) entry {
	label, method := "Pin to top", api.MethodSpacePin
	if sp.Pinned {
		label, method = "Unpin", api.MethodSpaceUnpin
	}
	id := sp.ID
	return entry{label, func(m *Model) { m.client.Act(method, api.Target{ID: id}) }}
}
