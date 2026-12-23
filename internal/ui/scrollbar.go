// The thumb and its drag follow herdr (src/ui/scrollbar.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"math"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// scrollbar maps the scrollback of a pane to a column of track rows. hidden is
// how many rows do not fit the screen, offset how many of them lie below it.
type scrollbar struct {
	track, hidden, offset int
	top, length           int // the thumb
}

func newScrollbar(s *proto.Screen, track int) scrollbar {
	return makeScrollbar(int(s.Scroll.Total), int(s.Rows), int(s.Scroll.Offset), track)
}

func makeScrollbar(total, rows, offset, track int) scrollbar {
	b := scrollbar{track: track, hidden: max(total-rows, 0), offset: offset}
	if b.hidden == 0 || track <= 0 {
		return b
	}
	b.offset = min(b.offset, b.hidden)
	b.length = min(max(share(rows, track, total), 1), track)
	b.top = share(b.hidden-b.offset, track-b.length, b.hidden)
	return b
}

// share returns a*b/c, rounded.
func share(a, b, c int) int { return int(math.Round(float64(a) * float64(b) / float64(c))) }

func (b scrollbar) onThumb(row int) bool { return row >= b.top && row < b.top+b.length }

// offsetAt returns the offset for which the thumb starts at row.
func (b scrollbar) offsetAt(row int) int {
	room := b.track - b.length
	if room <= 0 {
		return 0
	}
	return b.hidden - share(min(max(row, 0), room), b.hidden, room)
}

// drag returns the offset to which a gesture on the bar takes the thumb. A
// click beside the thumb brings its middle there. grab keeps where the thumb
// was taken, y is that of the bar.
func (b scrollbar) drag(g Gesture, y int, grab *int) (offset int, ok bool) {
	switch {
	case g.Button != Left:
		return 0, false
	case g.Kind == Click || g.Kind == DoubleClick:
		if b.onThumb(g.LY) {
			return 0, false
		}
		*grab = b.length / 2
	case g.Kind == DragStart:
		*grab = b.length / 2
		if start := g.StartY - y; b.onThumb(start) {
			*grab = start - b.top
		}
	case g.Kind != DragMove && g.Kind != DragEnd:
		return 0, false
	}
	return b.offsetAt(g.LY - *grab), true
}

func (b scrollbar) draw(c *canvas, x, y int, focused bool) {
	thumb := uv.Cell{Content: "▕", Width: 1, Style: look.Current().Frame}
	track := uv.Cell{Content: "▕", Width: 1, Style: faint(look.Current().Frame)}
	if focused {
		thumb.Content = "▐"
	}
	for row := range b.track {
		if b.onThumb(row) {
			c.SetCell(x, y+row, &thumb)
		} else {
			c.SetCell(x, y+row, &track)
		}
	}
}

func faint(s uv.Style) uv.Style {
	s.Attrs |= uv.AttrFaint
	return s
}
