package ui

import (
	"slices"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The places of a group where something dragged can be dropped: beside it on one of four sides, or into it. Nothing
// here depends on what is dragged.

type dropSide int

const (
	dropIn dropSide = iota
	dropLeft
	dropRight
	dropUp
	dropDown
)

// dropDirections are the sides beside a group.
var dropDirections = map[dropSide]state.Direction{
	dropLeft: state.Left, dropRight: state.Right, dropUp: state.Up, dropDown: state.Down,
}

// dropZone is the tile that stands for one place.
type dropZone struct {
	side dropSide
	at   Rect
}

// dropZones divides the room of a group into the tiles of the places offered: a quarter at the left and right, and
// between them the upper edge, the middle and the lower edge. Each has at least a cell.
func dropZones(room Rect, offered func(dropSide) bool) (zones []dropZone) {
	side, edge := max(room.Width/4, 1), max(room.Height*28/100, 1)
	x, w := room.X+side, room.Width-2*side
	for _, z := range []dropZone{
		{dropLeft, Rect{room.X, room.Y, side, room.Height}},
		{dropRight, Rect{room.X + room.Width - side, room.Y, side, room.Height}},
		{dropUp, Rect{x, room.Y, w, edge}},
		{dropDown, Rect{x, room.Y + room.Height - edge, w, edge}},
		{dropIn, Rect{x, room.Y + edge, w, room.Height - 2*edge}},
	} {
		if z.at.Width > 0 && z.at.Height > 0 && offered(z.side) {
			zones = append(zones, z)
		}
	}
	return zones
}

// edgeZones are the tiles at the edges of a room for what can be put at a side of all that is in it.
func edgeZones(room Rect, offered func(dropSide) bool) (zones []dropZone) {
	side, edge := max(room.Width/5, 1), max(room.Height/5, 1)
	x, w := room.X+side, room.Width-2*side
	y, h := room.Y+edge, room.Height-2*edge
	for _, z := range []dropZone{
		{dropLeft, Rect{room.X, y, side, h}},
		{dropRight, Rect{room.X + room.Width - side, y, side, h}},
		{dropUp, Rect{x, room.Y, w, edge}},
		{dropDown, Rect{x, room.Y + room.Height - edge, w, edge}},
	} {
		if z.at.Width > 0 && z.at.Height > 0 && offered(z.side) {
			zones = append(zones, z)
		}
	}
	return zones
}

// edgeAt is the tile of the edge of room that is closest to x, y in it, none if that has no tile.
func edgeAt(zones []dropZone, room Rect, x, y int) (dropZone, bool) {
	across, down := (float64(x-room.X)+0.5)/float64(room.Width), (float64(y-room.Y)+0.5)/float64(room.Height)
	near, least := dropIn, 1.0
	for i, far := range []float64{across, 1 - across, down, 1 - down} {
		if far < least {
			near, least = dropLeft+dropSide(i), far
		}
	}
	i := slices.IndexFunc(zones, func(z dropZone) bool { return z.side == near })
	if i < 0 {
		return dropZone{}, false
	}
	return zones[i], true
}

func zoneAt(zones []dropZone, x, y int) (dropZone, bool) {
	for _, z := range zones {
		if z.at.contains(x, y) {
			return z, true
		}
	}
	return dropZone{}, false
}

// dropRoom is the part of the room of a group that what is dropped on a side gets.
func dropRoom(room Rect, side dropSide) Rect {
	half, high := room.Width/2, room.Height/2
	switch side {
	case dropLeft:
		room.Width = half
	case dropRight:
		room.X, room.Width = room.X+room.Width-half, half
	case dropUp:
		room.Height = high
	case dropDown:
		room.Y, room.Height = room.Y+room.Height-high, high
	}
	return room
}

// drawDropZones draws the tiles. That under the pointer, if any, stands out, and so does the room it would give.
func (c *canvas) drawDropZones(zones []dropZone, hit dropZone, gives Rect) {
	t := look.Current()
	c.restyle(gives, t.Selected)
	for _, z := range zones {
		frame, label := t.Frame, t.Button
		if z == hit {
			frame, label = t.Focus, t.ButtonAccent
		}
		c.drawDropZone(z, frame, label)
	}
}

// restyle gives the cells of r a style and leaves their text.
func (c *canvas) restyle(r Rect, style uv.Style) {
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			if cell := c.CellAt(x, y); cell != nil && cell.Width > 0 {
				lit := *cell
				lit.Style = style
				c.SetCell(x, y, &lit)
			}
		}
	}
}

var dropLabels = map[dropSide]string{dropIn: "Add as tab", dropLeft: "←", dropRight: "→", dropUp: "↑", dropDown: "↓"}

// drawDropZone draws the frame of a tile, where it has room for one, and its label in the middle.
func (c *canvas) drawDropZone(z dropZone, frame, label uv.Style) {
	r := z.at
	right, bottom := r.X+r.Width-1, r.Y+r.Height-1
	framed := r.Width > 2 && r.Height > 2
	if framed {
		set := func(x, y int, cell borderCell) {
			c.SetCell(x, y, &uv.Cell{Content: lineSymbols[cell], Width: 1, Style: frame})
		}
		for x := r.X + 1; x < right; x++ {
			set(x, r.Y, lineLeft|lineRight)
			set(x, bottom, lineLeft|lineRight)
		}
		for y := r.Y + 1; y < bottom; y++ {
			set(r.X, y, lineUp|lineDown)
			set(right, y, lineUp|lineDown)
		}
		set(r.X, r.Y, lineDown|lineRight)
		set(right, r.Y, lineDown|lineLeft)
		set(r.X, bottom, lineUp|lineRight)
		set(right, bottom, lineUp|lineLeft)
		r.X, r.Width = r.X+1, r.Width-2
	}
	text := dropLabels[z.side]
	if c.width.StringWidth(text) > r.Width {
		text = "+" // only the middle has a long one
	}
	if w := c.width.StringWidth(text) + 2; w <= r.Width {
		text = " " + text + " "
	}
	c.text(r.X+(r.Width-c.width.StringWidth(text))/2, r.Y+r.Height/2, r.Width, text, label)
}
