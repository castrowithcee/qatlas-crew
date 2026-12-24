// The borders, gaps and outer edges of panes follow apply_pane_chrome and zoomed_pane_borders of herdr
// (src/ui/panes.rs), Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package state

// Framing says how the panes of a tab are framed. The zero value frames each pane of a split on all sides.
type Framing struct {
	Borders string `json:"borders,omitempty"` // "" for split tabs only, FrameAlways or FrameOff
	NoOuter bool   `json:"no_outer,omitempty"`
	NoGaps  bool   `json:"no_gaps,omitempty"` // neighbors share one line
}

// The values of Framing.Borders beside "".
const (
	FrameAlways = "always"
	FrameOff    = "off"
)

// Sides are the sides of a pane that have a border.
type Sides uint8

// The sides of a pane.
const (
	SideTop Sides = 1 << iota
	SideBottom
	SideLeft
	SideRight
	allSides = SideTop | SideBottom | SideLeft | SideRight
)

// Frame is where a pane of a tab shows: Rect with its border, Inner the room for its contents.
type Frame struct {
	Pane        ID
	Rect, Inner Rect
	Sides       Sides
}

// Frames places the panes of the tab. A zoomed pane fills it alone.
func (t *Tab) Frames(f Framing) []Frame {
	tiles := t.Layout()
	split := !t.Root.leaf()
	framed := f.Borders != FrameOff && (split || f.Borders == FrameAlways)
	out := make([]Frame, 0, len(tiles))
	for _, tile := range tiles {
		r, right, below := tile.Rect, false, false
		if split && t.Zoomed == "" {
			right, below = neighbors(tile, tiles)
		}
		if f.Borders == FrameOff && !f.NoGaps { // a blank column or row keeps the panes apart
			if right && r.W > 1 {
				r.W--
			}
			if below && r.H > 1 {
				r.H--
			}
		}
		var sides Sides
		if framed {
			sides = t.sides(f, r, right, below)
		}
		out = append(out, Frame{Pane: tile.Pane, Rect: r, Inner: inside(r, sides), Sides: sides})
	}
	return out
}

// sides are those of a framed pane at r, with a neighbor to the right or below.
func (t *Tab) sides(f Framing, r Rect, right, below bool) Sides {
	if t.Zoomed != "" {
		if f.NoOuter {
			return 0
		}
		return allSides
	}
	sides := allSides
	if f.NoGaps && right {
		sides &^= SideRight
	}
	if f.NoGaps && below {
		sides &^= SideBottom
	}
	if !f.NoOuter {
		return sides
	}
	if r.X == 0 {
		sides &^= SideLeft
	}
	if r.Y == 0 {
		sides &^= SideTop
	}
	if r.X+r.W == t.Cols {
		sides &^= SideRight
	}
	if r.Y+r.H == t.Rows {
		sides &^= SideBottom
	}
	return sides
}

// neighbors reports whether another pane touches the right or lower edge.
func neighbors(t Tile, tiles []Tile) (right, below bool) {
	r := t.Rect
	for _, o := range tiles {
		q := o.Rect
		right = right || q.X == r.X+r.W && q.Y < r.Y+r.H && r.Y < q.Y+q.H
		below = below || q.Y == r.Y+r.H && q.X < r.X+r.W && r.X < q.X+q.W
	}
	return right, below
}

func inside(r Rect, s Sides) Rect {
	if s&SideLeft != 0 {
		r.X, r.W = r.X+1, r.W-1
	}
	if s&SideRight != 0 {
		r.W--
	}
	if s&SideTop != 0 {
		r.Y, r.H = r.Y+1, r.H-1
	}
	if s&SideBottom != 0 {
		r.H--
	}
	r.W, r.H = max(r.W, 0), max(r.H, 0)
	return r
}

// Reframe tells that panes of every tab may have another size than before.
func (s *Session) Reframe() {
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			s.emit(Event{Kind: EvTabResized, Space: sp.ID, Tab: t.ID})
		}
	}
}
