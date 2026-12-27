package state

import (
	"math"
	"slices"
)

// A row is a split with all splits of the same axis that follow it directly.
// Its areas are the nodes below it that are not such a split, in order. The
// row is dragged if any of its splits is, and even otherwise.

type area struct {
	node  *Node
	share float64 // of the row
}

func (n *Node) inRow(axis Axis) bool { return !n.leaf() && n.Axis == axis }

func (n *Node) areas(axis Axis, share float64, out []area) []area {
	if !n.inRow(axis) {
		return append(out, area{n, share})
	}
	out = n.First.areas(axis, share*n.Ratio, out)
	return n.Second.areas(axis, share*(1-n.Ratio), out)
}

func (n *Node) count(axis Axis) int {
	if !n.inRow(axis) {
		return 1
	}
	return n.First.count(axis) + n.Second.count(axis)
}

func (n *Node) dragged(axis Axis) bool {
	return n.inRow(axis) && (n.Dragged || n.First.dragged(axis) || n.Second.dragged(axis))
}

func (n *Node) setDragged(axis Axis, on bool) {
	if n.inRow(axis) {
		n.Dragged = on
		n.First.setDragged(axis, on)
		n.Second.setDragged(axis, on)
	}
}

// even gives every area of the row the same share.
func (n *Node) even(axis Axis) {
	if n.inRow(axis) {
		n.Ratio = float64(n.First.count(axis)) / float64(n.count(axis))
		n.First.even(axis)
		n.Second.even(axis)
	}
}

func (n *Node) isEven(axis Axis) bool {
	if !n.inRow(axis) {
		return true
	}
	want := float64(n.First.count(axis)) / float64(n.count(axis))
	return math.Abs(n.Ratio-want) < 1e-9 && n.First.isEven(axis) && n.Second.isEven(axis)
}

// assign sets the ratios of a row so that its areas get shares, and returns
// what is left of them and their sum.
func (n *Node) assign(axis Axis, shares []float64) ([]float64, float64) {
	if !n.inRow(axis) {
		return shares[1:], shares[0]
	}
	rest, first := n.First.assign(axis, shares)
	rest, second := n.Second.assign(axis, rest)
	n.Ratio = first / (first + second)
	return rest, first + second
}

// settle brings every row below n in order after its areas have changed.
func (n *Node) settle() {
	if n.leaf() {
		return
	}
	if n.dragged(n.Axis) {
		n.setDragged(n.Axis, true)
	} else {
		n.even(n.Axis)
	}
	for _, a := range n.areas(n.Axis, 1, nil) {
		a.node.settle()
	}
}

// rowOf returns the first split of the row that split belongs to.
func (n *Node) rowOf(split *Node) *Node {
	if n.leaf() {
		return nil
	}
	if n.holds(n.Axis, split) {
		return n
	}
	for _, a := range n.areas(n.Axis, 1, nil) {
		if top := a.node.rowOf(split); top != nil {
			return top
		}
	}
	return nil
}

func (n *Node) holds(axis Axis, split *Node) bool {
	return n.inRow(axis) && (n == split || n.First.holds(axis, split) || n.Second.holds(axis, split))
}

// giveAway hands the share of the area leaf of a dragged row to its neighbor on
// the side of the other part of parent, before leaf goes.
func (n *Node) giveAway(leaf, parent *Node) {
	top := n.rowOf(parent)
	if top == nil || !top.dragged(parent.Axis) {
		return
	}
	areas := top.areas(parent.Axis, 1, nil)
	i := slices.IndexFunc(areas, func(a area) bool { return a.node == leaf })
	j := i - 1
	if parent.First == leaf {
		j = i + 1
	}
	shares := sharesOf(areas)
	shares[j] += shares[i]
	shares[i] = 0
	top.assign(parent.Axis, shares)
	top.setDragged(parent.Axis, true)
}

func sharesOf(areas []area) []float64 {
	out := make([]float64, len(areas))
	for i, a := range areas {
		out[i] = a.share
	}
	return out
}

// cuts are the positions of the borders of a row of total cells, with 0 and
// total. Rounding the sum of the shares keeps a border in place while the
// shares before it stay, and even areas within one cell of each other.
func cuts(total int, areas []area) []int {
	n := len(areas)
	out := make([]int, n+1)
	sum := 0.0
	for i := 1; i < n; i++ {
		sum += areas[i-1].share
		at := max(int(math.Round(float64(total)*sum+1e-9)), out[i-1])
		if total >= n { // every area gets a cell
			at = max(min(at, total-(n-i)), out[i-1]+1)
		}
		out[i] = min(at, total)
	}
	out[n] = total
	return out
}

// along is the start and length of r on axis.
func along(r Rect, axis Axis) (int, int) {
	if axis == Column {
		return r.Y, r.H
	}
	return r.X, r.W
}

// slice is the part of r from cell from to cell to on axis.
func slice(r Rect, axis Axis, from, to int) Rect {
	if axis == Column {
		return Rect{r.X, r.Y + from, r.W, to - from}
	}
	return Rect{r.X + from, r.Y, to - from, r.H}
}

// walk calls visit for n in r and every node below it, each before its parts.
// at is the first column or row of the second part of a split.
func (n *Node) walk(r Rect, visit func(n *Node, r Rect, at int)) {
	if n.leaf() {
		visit(n, r, 0)
		return
	}
	_, total := along(r, n.Axis)
	n.walkRow(n.Axis, r, cuts(total, n.areas(n.Axis, 1, nil)), visit)
}

// walkRow is walk within a row in r. at are the cuts from the first area of n.
func (n *Node) walkRow(axis Axis, r Rect, at []int, visit func(*Node, Rect, int)) {
	if !n.inRow(axis) {
		n.walk(slice(r, axis, at[0], at[1]), visit)
		return
	}
	start, _ := along(r, axis)
	first := n.First.count(axis)
	visit(n, slice(r, axis, at[0], at[n.count(axis)]), start+at[first])
	n.First.walkRow(axis, r, at, visit)
	n.Second.walkRow(axis, r, at[first:], visit)
}

func (n *Node) rect(r Rect, of *Node) (found Rect) {
	n.walk(r, func(node *Node, at Rect, _ int) {
		if node == of {
			found = at
		}
	})
	return found
}

// move takes the border of split, a part of the tree n in r, to ratio of the
// room of split. Only the two areas at the border change, and each keeps at
// least MinRatio of their common room.
func (n *Node) move(r Rect, split *Node, ratio float64) {
	top, axis := n.rowOf(split), split.Axis
	rowStart, rowLen := along(n.rect(r, top), axis)
	start, length := along(n.rect(r, split), axis)
	if math.IsNaN(ratio) {
		ratio = 0.5
	}
	pos := (float64(start-rowStart) + ratio*float64(length)) / float64(max(rowLen, 1))

	areas := top.areas(axis, 1, nil)
	right := slices.IndexFunc(areas, func(a area) bool { return a.node == split.Second.firstArea(axis) })
	shares := sharesOf(areas)
	from := 0.0
	for _, s := range shares[:right-1] {
		from += s
	}
	pair := shares[right-1] + shares[right]
	left := math.Min((1-MinRatio)*pair, math.Max(MinRatio*pair, pos-from))
	shares[right-1], shares[right] = left, pair-left
	top.assign(axis, shares)
	top.setDragged(axis, true)
}

func (n *Node) firstArea(axis Axis) *Node {
	for n.inRow(axis) {
		n = n.First
	}
	return n
}

// keepSaved marks the uneven rows of a session saved before rows were marked as
// dragged, and gives their areas the cells that each split rounded on its own
// gave them, so that nothing moves.
func (n *Node) keepSaved(r Rect) {
	if n.leaf() {
		return
	}
	axis := n.Axis
	_, total := along(r, axis)
	if !n.dragged(axis) && !n.isEven(axis) {
		if shares := n.roundedShares(axis, r, total, nil); !slices.Contains(shares, 0) {
			n.assign(axis, shares)
		}
		n.setDragged(axis, true)
	}
	areas := n.areas(axis, 1, nil)
	at := cuts(total, areas)
	for i, a := range areas {
		a.node.keepSaved(slice(r, axis, at[i], at[i+1]))
	}
}

func (n *Node) roundedShares(axis Axis, r Rect, total int, out []float64) []float64 {
	if !n.inRow(axis) {
		_, length := along(r, axis)
		return append(out, float64(length)/float64(max(total, 1)))
	}
	a, b := splitRect(r, axis, n.Ratio)
	return n.Second.roundedShares(axis, b, total, n.First.roundedShares(axis, a, total, out))
}

// splitOf returns the split that has the border on side d of a leaf, nil for
// none. With d 0 it is the one the leaf is a part of.
func (n *Node) splitOf(leaf ID, d Direction) *Node {
	if d == 0 {
		_, parent := findLeaf(n, nil, leaf)
		return parent
	}
	var split *Node
	for !n.leaf() {
		inFirst, _ := findLeaf(n.First, n, leaf)
		if n.Axis == d.axis() && (inFirst != nil) == d.after() {
			split = n
		}
		if inFirst != nil {
			n = n.First
		} else {
			n = n.Second
		}
	}
	return split
}

// evenOut gives the areas of the row of split the same size.
func (n *Node) evenOut(split *Node) {
	top := n.rowOf(split)
	top.setDragged(split.Axis, false)
	top.even(split.Axis)
}

// EvenRow gives all areas of a row the same size again, and the row no longer
// counts as dragged: the row of the border on side d of a pane, or with d 0 the
// row the pane is in.
func (s *Session) EvenRow(pane ID, d Direction) error {
	if d != 0 && !d.valid() {
		return invalidDirection(d)
	}
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	split := t.Root.splitOf(pane, d)
	if split == nil {
		return noBorder(pane)
	}
	t.Root.evenOut(split)
	s.emit(Event{Kind: EvLayoutChanged, Space: sp.ID, Tab: t.ID})
	return nil
}
