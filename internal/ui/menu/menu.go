// Package menu is a context menu: a framed list of choices at a place on the
// screen, which stays inside it and scrolls where it does not fit. It knows
// nothing of what its choices do.
package menu

import (
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Menu is a list of choices. X, Y is where it opened and At the selected one.
// Labels are drawn as they are: they must hold no control characters. Method is
// how the screen measures them.
type Menu struct {
	Labels []string
	Method ansi.Method
	X, Y   int
	At     int
	first  int
}

// Rect is a block of screen cells.
type Rect struct{ X, Y, Width, Height int }

// Box is where the menu shows on a screen of the given size.
func (m *Menu) Box(width, height int) Rect {
	w := 0
	for _, l := range m.Labels {
		w = max(w, m.Method.StringWidth(l))
	}
	w, h := max(min(w+4, width), 0), max(min(len(m.Labels)+2, height), 0)
	return Rect{max(min(m.X, width-w), 0), max(min(m.Y, height-h), 0), w, h}
}

// inner is the room for choices. A box too small for a frame has none.
func inner(box Rect) Rect {
	if box.Width < 3 || box.Height < 3 {
		return box
	}
	return Rect{box.X + 1, box.Y + 1, box.Width - 2, box.Height - 2}
}

// Rows calls fn for every choice that shows, with where it is.
func (m *Menu) Rows(width, height int, fn func(i int, r Rect)) {
	r := inner(m.Box(width, height))
	if r.Height <= 0 || r.Width <= 0 {
		return
	}
	m.first = max(min(m.first, m.At, len(m.Labels)-r.Height), m.At-r.Height+1, 0)
	for i := m.first; i < min(len(m.Labels), m.first+r.Height); i++ {
		fn(i, Rect{r.X, r.Y + i - m.first, r.Width, 1})
	}
}

// First is the first choice that showed.
func (m *Menu) First() int { return m.first }

// Scroll shows the rows choices from first on and keeps the selected one among
// them.
func (m *Menu) Scroll(first, rows int) {
	m.first = first
	m.At = max(min(m.At, first+rows-1), first)
}

// Move selects the choice so many rows further, without going round.
func (m *Menu) Move(by int) { m.At = max(min(m.At+by, len(m.Labels)-1), 0) }

// Cells is what a menu is drawn on.
type Cells interface{ SetCell(x, y int, c *uv.Cell) }

// Draw draws the menu over what is on the screen.
func (m *Menu) Draw(s Cells, width, height int, frame, selected uv.Style) {
	box := m.Box(width, height)
	set := func(x, y int, text string, style uv.Style) {
		s.SetCell(x, y, &uv.Cell{Content: text, Width: 1, Style: style})
	}
	for y := box.Y; y < box.Y+box.Height; y++ {
		for x := box.X; x < box.X+box.Width; x++ {
			set(x, y, " ", uv.Style{})
		}
	}
	if inner(box) != box {
		right, bottom := box.X+box.Width-1, box.Y+box.Height-1
		for x := box.X + 1; x < right; x++ {
			set(x, box.Y, "─", frame)
			set(x, bottom, "─", frame)
		}
		for y := box.Y + 1; y < bottom; y++ {
			set(box.X, y, "│", frame)
			set(right, y, "│", frame)
		}
		set(box.X, box.Y, "┌", frame)
		set(right, box.Y, "┐", frame)
		set(box.X, bottom, "└", frame)
		set(right, bottom, "┘", frame)
	}
	m.Rows(width, height, func(i int, r Rect) {
		style := uv.Style{}
		if i == m.At {
			style = selected
		}
		for x := range r.Width {
			set(r.X+x, r.Y, " ", style)
		}
		rest := m.Labels[i]
		for x := 1; rest != ""; {
			text, w := ansi.FirstGraphemeCluster(rest, m.Method)
			if text == "" || x+w > r.Width {
				break
			}
			if w > 0 {
				s.SetCell(r.X+x, r.Y, &uv.Cell{Content: text, Width: w, Style: style})
			}
			x, rest = x+w, rest[len(text):]
		}
	})
}
