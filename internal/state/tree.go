package state

import "math"

// Axis says how a split places its two children.
type Axis uint8

const (
	// Row places the children side by side.
	Row Axis = iota + 1
	// Column places the children one above the other.
	Column
)

// Direction is a side of a stack. As a split direction it says where the new
// one goes.
type Direction uint8

// The four directions.
const (
	Left Direction = iota + 1
	Right
	Up
	Down
)

func (d Direction) valid() bool { return d >= Left && d <= Down }

func (d Direction) axis() Axis {
	if d == Left || d == Right {
		return Row
	}
	return Column
}

func (d Direction) after() bool { return d == Right || d == Down }

// Ratio limits keep every split visible.
const (
	MinRatio = 0.1
	MaxRatio = 0.9
)

func clampRatio(r float64) float64 {
	if math.IsNaN(r) {
		return 0.5
	}
	return math.Min(MaxRatio, math.Max(MinRatio, r))
}

// Rect is a cell rectangle.
type Rect struct{ X, Y, W, H int }

// Tile is the area of one stack.
type Tile struct {
	Stack ID
	Rect  Rect
}

// Node is a part of a space: a stack, or a split of two children. Ratio is the share
// of First along Axis. Dragged says that somebody chose the sizes of the row of the
// split, which otherwise stays even.
type Node struct {
	Stack   ID      `json:"stack,omitempty"`
	Axis    Axis    `json:"axis,omitempty"`
	Ratio   float64 `json:"ratio,omitempty"`
	Dragged bool    `json:"dragged,omitempty"`
	First   *Node   `json:"first,omitempty"`
	Second  *Node   `json:"second,omitempty"`
}

func (n *Node) leaf() bool { return n.Stack != "" }

func (n *Node) firstLeaf() ID {
	for !n.leaf() {
		n = n.First
	}
	return n.Stack
}

// findLeaf returns the leaf with the given ID and its parent (nil for the
// root).
func findLeaf(n, parent *Node, id ID) (leaf, par *Node) {
	if n.leaf() {
		if n.Stack == id {
			return n, parent
		}
		return nil, nil
	}
	if l, p := findLeaf(n.First, n, id); l != nil {
		return l, p
	}
	return findLeaf(n.Second, n, id)
}

// splitLeaf turns leaf, a leaf below n, into a split that holds what it held
// and the new leaf nw. ratio is the share of the new one, 0 for none in
// particular.
func (n *Node) splitLeaf(leaf, nw *Node, d Direction, ratio float64) {
	leaf.Dragged = ratio != 0
	if ratio == 0 {
		ratio = 0.5
	}
	ratio = clampRatio(ratio)
	old := &Node{Stack: leaf.Stack}
	leaf.Stack, leaf.Axis = "", d.axis()
	if d.after() {
		leaf.First, leaf.Second, leaf.Ratio = old, nw, 1-ratio
	} else {
		leaf.First, leaf.Second, leaf.Ratio = nw, old, ratio
	}
	n.settle()
}

// dropLeaf takes leaf out of the tree n, where parent is the split it is in.
// The rest of parent takes its place.
func (n *Node) dropLeaf(leaf, parent *Node) {
	n.giveAway(leaf, parent)
	*parent = *parent.other(leaf)
	n.settle()
}

// other is the part of a split that is not the given one.
func (n *Node) other(part *Node) *Node {
	if n.First == part {
		return n.Second
	}
	return n.First
}

// tiles are the areas of the leaves.
func (n *Node) tiles(r Rect, out []Tile) []Tile {
	n.walk(r, func(node *Node, at Rect, _ int) {
		if node.leaf() {
			out = append(out, Tile{node.Stack, at})
		}
	})
	return out
}

func (n *Node) borders(r Rect, out []Border) []Border {
	n.walk(r, func(node *Node, area Rect, pos int) {
		if node.leaf() {
			return
		}
		at := Border{Side: Right, Area: area, Pos: pos}
		if node.Axis == Column {
			at.Side = Down
		}
		// The leaf whose nearest split with a border on that side is node.
		near := node.First
		for !near.leaf() {
			if near.Axis == node.Axis {
				near = near.Second
			} else {
				near = near.First
			}
		}
		at.Stack = near.Stack
		out = append(out, at)
	})
	return out
}

// neighbor returns the stack next to from in direction d, preferring the one
// that shares the longest edge.
func neighbor(tiles []Tile, from ID, d Direction) (ID, bool) {
	var src Rect
	for _, t := range tiles {
		if t.Stack == from {
			src = t.Rect
		}
	}
	best, bestOverlap := ID(""), 0
	for _, t := range tiles {
		if t.Stack == from || !adjacent(src, t.Rect, d) {
			continue
		}
		if o := overlap(src, t.Rect, d); o > bestOverlap {
			best, bestOverlap = t.Stack, o
		}
	}
	return best, best != ""
}

func adjacent(a, b Rect, d Direction) bool {
	switch d {
	case Left:
		return b.X+b.W == a.X
	case Right:
		return b.X == a.X+a.W
	case Up:
		return b.Y+b.H == a.Y
	default:
		return b.Y == a.Y+a.H
	}
}

// overlap is the shared length along the edge between a and b.
func overlap(a, b Rect, d Direction) int {
	if d.axis() == Row {
		return min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	}
	return min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
}
