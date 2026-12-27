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

// Direction is a side of a pane. As a split direction it says where the new
// pane goes.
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

// Tile is the area of one pane.
type Tile struct {
	Pane ID
	Rect Rect
}

// Pane is a leaf of the split tree. The terminal behind it lives elsewhere.
type Pane struct {
	ID   ID     `json:"id"`
	Name string `json:"name,omitempty"`
	// AgentName names the agent in the pane, see NameAgent.
	AgentName string `json:"agent_name,omitempty"`
	Over      *Cover `json:"over,omitempty"` // set while the pane lies over its tab
}

// Node is a pane (Pane set) or a split of two children. Ratio is the share of
// First along Axis. Dragged says that somebody chose the sizes of the row of
// the split, which otherwise stays even.
type Node struct {
	Pane    *Pane   `json:"pane,omitempty"`
	Axis    Axis    `json:"axis,omitempty"`
	Ratio   float64 `json:"ratio,omitempty"`
	Dragged bool    `json:"dragged,omitempty"`
	First   *Node   `json:"first,omitempty"`
	Second  *Node   `json:"second,omitempty"`
}

func (n *Node) leaf() bool { return n.Pane != nil }

func (n *Node) leaves() []*Pane {
	if n.leaf() {
		return []*Pane{n.Pane}
	}
	return append(n.First.leaves(), n.Second.leaves()...)
}

func (n *Node) firstLeaf() *Pane {
	for !n.leaf() {
		n = n.First
	}
	return n.Pane
}

// findLeaf returns the node holding pane id and that node's parent (nil for
// the root).
func findLeaf(n, parent *Node, id ID) (leaf, par *Node) {
	if n.leaf() {
		if n.Pane.ID == id {
			return n, parent
		}
		return nil, nil
	}
	if l, p := findLeaf(n.First, n, id); l != nil {
		return l, p
	}
	return findLeaf(n.Second, n, id)
}

// splitLeaf turns leaf into a split that holds its old pane and p. ratio is
// the share of the new pane, 0 for none in particular. The caller settles the
// tree.
func splitLeaf(leaf *Node, p *Pane, d Direction, ratio float64) {
	leaf.Dragged = ratio != 0
	if ratio == 0 {
		ratio = 0.5
	}
	ratio = clampRatio(ratio)
	old := &Node{Pane: leaf.Pane}
	nw := &Node{Pane: p}
	leaf.Pane, leaf.Axis = nil, d.axis()
	if d.after() {
		leaf.First, leaf.Second, leaf.Ratio = old, nw, 1-ratio
	} else {
		leaf.First, leaf.Second, leaf.Ratio = nw, old, ratio
	}
}

// splitRect divides r so the two parts cover it exactly. Each part gets at
// least one cell when r has two or more. It is how rows were laid out before,
// see keepSaved.
func splitRect(r Rect, axis Axis, ratio float64) (Rect, Rect) {
	total := r.W
	if axis == Column {
		total = r.H
	}
	first := int(math.Round(float64(total) * ratio))
	first = max(min(first, total-1), min(1, total))
	if axis == Row {
		return Rect{r.X, r.Y, first, r.H}, Rect{r.X + first, r.Y, total - first, r.H}
	}
	return Rect{r.X, r.Y, r.W, first}, Rect{r.X, r.Y + first, r.W, total - first}
}

func (n *Node) tiles(r Rect, out []Tile) []Tile {
	n.walk(r, func(node *Node, at Rect, _ int) {
		if node.leaf() {
			out = append(out, Tile{node.Pane.ID, at})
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
		// The pane whose nearest split with a border on that side is node.
		near := node.First
		for !near.leaf() {
			if near.Axis == node.Axis {
				near = near.Second
			} else {
				near = near.First
			}
		}
		at.Pane = near.Pane.ID
		out = append(out, at)
	})
	return out
}

// neighbor returns the pane next to from in direction d, preferring the one
// that shares the longest edge.
func neighbor(tiles []Tile, from ID, d Direction) (ID, bool) {
	var src Rect
	for _, t := range tiles {
		if t.Pane == from {
			src = t.Rect
		}
	}
	best, bestOverlap := ID(""), 0
	for _, t := range tiles {
		if t.Pane == from || !adjacent(src, t.Rect, d) {
			continue
		}
		if o := overlap(src, t.Rect, d); o > bestOverlap {
			best, bestOverlap = t.Pane, o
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
