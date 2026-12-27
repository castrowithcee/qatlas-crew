package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Pinned spaces come first in the session. A line separates them and their
// agents from the rest, and each group is ordered on its own.

const pinSign = "★"

// cutsAt lists the entries of n that are not pinned below a pinned one.
func cutsAt(n int, pinned, entry func(int) bool) []int {
	var out []int
	for i := 1; i < n; i++ {
		if pinned(i-1) && !pinned(i) && entry(i) {
			out = append(out, i)
		}
	}
	return out
}

// spaceCuts are the lines of a list of spaces, one for each machine at most.
func spaceCuts(rows []sideEntry) []int {
	return cutsAt(len(rows), func(i int) bool { return rows[i].pinned() }, func(i int) bool { return rows[i].space != nil })
}

func agentCuts(agents []agentEntry) []int {
	return cutsAt(len(agents), func(i int) bool { return agents[i].space.Pinned }, func(int) bool { return true })
}

// newCutList is a side list with a row for a line above the entries cuts.
func newCutList(body Rect, heights []int, first int, cuts ...int) sideList {
	for _, i := range cuts {
		heights[i]++
	}
	l := newSideList(body, heights, first)
	l.lines = cuts
	return l
}

// cuts reports that the line shows above entry i, which needs a row besides it.
func (l sideList) cuts(i int) bool { return slices.Contains(l.lines, i) && l.height(i) > 1 }

// drawCut draws the line above entry i, whose own room is r.
func drawCut(c *canvas, l sideList, i int, r Rect) {
	if l.cuts(i) {
		c.rule(Rect{r.X, r.Y - 1, r.Width, 1}, look.Current().Quiet)
	}
}

// drawPin marks a pinned space at the right of its row, left of the fold mark,
// and returns the room that is left for the name.
func drawPin(c *canvas, r Rect, folds bool) int {
	x := r.X + r.Width - 1
	if folds {
		x -= 2
	}
	c.line(x, r.Y, 1, span{pinSign, look.Current().Quiet})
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

// dropsBefore reports where a dragged space can go among the entries of its
// machine: before entry i, or at the end for i == len(entries). That is among
// the spaces pinned like it, and for a pinned one also right after the last of
// them.
func dropsBefore(dragged state.ID, entries []sideEntry) func(int) bool {
	pinned := slices.ContainsFunc(entries, func(e sideEntry) bool { return e.id() == dragged && e.pinned() })
	cuts := spaceCuts(entries)
	return func(i int) bool {
		if i == len(entries) {
			return !pinned || i > 0 && entries[i-1].space.Pinned
		}
		return entries[i].group == nil && (entries[i].space.Pinned == pinned || pinned && slices.Contains(cuts, i))
	}
}

// cutItem is the line between the pinned entries of the switcher and the rest.
func cutItem() switchItem { return switchItem{spans: []span{{"  ", look.Current().Quiet}}, rule: true} }

func (m *Model) pinEntry(sp *state.Space) entry {
	label, method := "Pin to top", api.MethodSpacePin
	if sp.Pinned {
		label, method = "Unpin", api.MethodSpaceUnpin
	}
	id := sp.ID
	return entry{label: label, run: func(m *Model) { m.client.Act(method, api.Target{ID: id}) }}
}
