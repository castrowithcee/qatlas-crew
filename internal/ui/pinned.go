package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Pinned spaces come first in the session. A line separates them and their
// agents from the rest, and each group is ordered on its own. With other
// machines those of all of them stand in a section of their own, in an order
// the client keeps.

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

// spaceCuts is the line of a list of spaces. With headings there is none.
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

// placedSpace is a space with the machine it is on.
type placedSpace struct {
	view  *machineView
	space *state.Space
}

func (p placedSpace) key() state.ID { return scopedID(p.view.ID, p.space.ID) }

// listed are the spaces in the order the lists show them.
func (m *Model) listed() []placedSpace {
	views := m.views()
	var out []placedSpace
	if m.grouped() {
		out = m.pinnedSpaces(views)
	}
	for _, v := range views {
		for _, sp := range v.c.Spaces() {
			if !sp.Pinned || !m.grouped() {
				out = append(out, placedSpace{v, sp})
			}
		}
	}
	return out
}

// unpinned are the spaces of a machine that stand below its heading.
func unpinned(v *machineView) (out []placedSpace) {
	for _, sp := range v.c.Spaces() {
		if !sp.Pinned {
			out = append(out, placedSpace{v, sp})
		}
	}
	return out
}

// pinnedSpaces are those of all machines in the order the user dragged them,
// new ones at the end.
func (m *Model) pinnedSpaces(views []*machineView) (out []placedSpace) {
	for _, v := range views {
		for _, sp := range v.c.Spaces() {
			if sp.Pinned {
				out = append(out, placedSpace{v, sp})
			}
		}
	}
	at := func(p placedSpace) int {
		if i := slices.Index(m.side.PinOrder, p.key()); i >= 0 {
			return i
		}
		return len(m.side.PinOrder)
	}
	slices.SortStableFunc(out, func(a, b placedSpace) int { return at(a) - at(b) })
	return out
}

// movePinned puts a space of "Pinned" before another one, or at the end.
func (m *Model) movePinned(key, before state.ID) {
	if key == before {
		return
	}
	var order []state.ID
	for _, p := range m.pinnedSpaces(m.views()) {
		if p.key() != key {
			order = append(order, p.key())
		}
	}
	to := slices.Index(order, before)
	if to < 0 {
		to = len(order)
	}
	m.side.PinOrder = keepUnlisted(m.side.PinOrder, slices.Insert(order, to, key))
	m.side.save()
	m.relayout()
}

// keepUnlisted is listed, with what is only in saved left in its place: the
// spaces of a machine that is not there just now.
func keepUnlisted(saved, listed []state.ID) []state.ID {
	var out []state.ID
	next := 0
	for _, key := range saved {
		if !slices.Contains(listed, key) {
			out = append(out, key)
		} else if next < len(listed) {
			out = append(out, listed[next])
			next++
		}
	}
	return append(out, listed[next:]...)
}

// dropsBefore reports where a dragged space can go among the entries of its
// section: before entry i, or at the end for i == len(entries). That is among
// the spaces pinned like it, and for a pinned one also right after the last of
// them.
func dropsBefore(dragged state.ID, entries []sideEntry) func(int) bool {
	pinned := slices.ContainsFunc(entries, func(e sideEntry) bool { return e.key() == dragged && e.pinned() })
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
