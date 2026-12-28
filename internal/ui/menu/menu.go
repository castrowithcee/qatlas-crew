// Package menu is a context menu: a framed list of choices at a place on the
// screen, which stays inside it and scrolls where it does not fit. It knows
// nothing of what its choices do.
package menu

import (
	"slices"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Menu is a list of choices. X, Y is where it opened and At the selected one.
// Labels, Icons and Keys are drawn as they are: they must hold no control
// characters. Method is how the screen measures them. Icons, Keys and Cuts may
// be shorter than Labels.
type Menu struct {
	Labels []string
	Icons  []string // before the label, "" for none
	Keys   []string // at the right edge, "" for none
	Cuts   []bool   // a line stands above that choice
	Method ansi.Method
	X, Y   int
	At     int
	first  int
	// followed is the choice, counted from 1, that was brought into view last, and room the rows then.
	followed, room int
}

// Rect is a block of screen cells.
type Rect struct{ X, Y, Width, Height int }

// columns are the widths of a row: the icon with its blank, the label and the
// longest key.
type columns struct{ icon, label, key int }

func at(list []string, i int) string {
	if i < len(list) {
		return list[i]
	}
	return ""
}

// layout measures the menu on a screen of the given width. The keys go first
// where there is no room for them.
func (m *Menu) layout(width int) (c columns, w int) {
	for i, l := range m.Labels {
		c.label = max(c.label, m.Method.StringWidth(l))
		if icon := at(m.Icons, i); icon != "" {
			c.icon = max(c.icon, m.Method.StringWidth(icon)+1)
		}
		c.key = max(c.key, m.Method.StringWidth(at(m.Keys, i)))
	}
	w = c.icon + c.label + 4
	if c.key > 0 && w+c.key+2 <= width {
		return c, w + c.key + 2
	}
	c.key = 0
	return c, max(min(w, width), 0)
}

// lines are the rows of the menu from top to bottom: a choice, or -1 for a line.
func (m *Menu) lines() []int {
	out := make([]int, 0, len(m.Labels))
	for i := range m.Labels {
		if i > 0 && i < len(m.Cuts) && m.Cuts[i] {
			out = append(out, -1)
		}
		out = append(out, i)
	}
	return out
}

// Len is the number of rows, lines included.
func (m *Menu) Len() int { return len(m.lines()) }

// Box is where the menu shows on a screen of the given size.
func (m *Menu) Box(width, height int) Rect {
	_, w := m.layout(width)
	h := max(min(m.Len()+2, height), 0)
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
	m.shown(width, height, func(i int, r Rect) {
		if i >= 0 {
			fn(i, r)
		}
	})
}

// shown calls fn for every row that shows, a line as -1.
func (m *Menu) shown(width, height int, fn func(i int, r Rect)) {
	r := inner(m.Box(width, height))
	if r.Height <= 0 || r.Width <= 0 {
		return
	}
	lines := m.lines()
	sel := max(slices.Index(lines, m.At), 0)
	if m.followed != m.At+1 || m.room != r.Height {
		m.followed, m.room = m.At+1, r.Height
		m.first = max(min(m.first, sel), sel-r.Height+1)
	}
	m.first = max(min(m.first, len(lines)-r.Height), 0)
	for y := m.first; y < min(len(lines), m.first+r.Height); y++ {
		fn(lines[y], Rect{r.X, r.Y + y - m.first, r.Width, 1})
	}
}

// First is the first row that showed.
func (m *Menu) First() int { return m.first }

// Scroll shows the rows from first on and keeps the selected choice among them.
func (m *Menu) Scroll(first, rows int) {
	m.first = first
	lines := m.lines()
	shown := slices.DeleteFunc(slices.Clone(lines[max(min(first, len(lines)), 0):max(min(first+rows, len(lines)), 0)]),
		func(i int) bool { return i < 0 })
	if len(shown) > 0 {
		m.At = max(min(m.At, shown[len(shown)-1]), shown[0])
	}
}

// Wheel scrolls by rows and leaves the selected choice where it is.
func (m *Menu) Wheel(rows int) { m.first = max(m.first+rows, 0) }

// Reveal brings the selected choice back into view on a screen of the given size and reports whether it was out of it.
func (m *Menu) Reveal(width, height int) bool {
	shows := false
	m.Rows(width, height, func(i int, _ Rect) { shows = shows || i == m.At })
	if shows || len(m.Labels) == 0 || inner(m.Box(width, height)).Height <= 0 {
		return false
	}
	m.followed = 0
	return true
}

// Move selects the choice so many rows further, without going round.
func (m *Menu) Move(by int) { m.At = max(min(m.At+by, len(m.Labels)-1), 0) }

// Cells is what a menu is drawn on.
type Cells interface{ SetCell(x, y int, c *uv.Cell) }

// Styles are those of the frame with its lines, of the selected choice, of the
// keys and of the key of the selected choice.
type Styles struct {
	Frame, Selected, Key, SelectedKey uv.Style
	// Chars are those of look.FrameChars, round ones if empty.
	Chars [6]string
}

// Draw draws the menu over what is on the screen.
func (m *Menu) Draw(s Cells, width, height int, look Styles) {
	box := m.Box(width, height)
	set := func(x, y int, text string, style uv.Style) {
		s.SetCell(x, y, &uv.Cell{Content: text, Width: 1, Style: style})
	}
	for y := box.Y; y < box.Y+box.Height; y++ {
		for x := box.X; x < box.X+box.Width; x++ {
			set(x, y, " ", uv.Style{})
		}
	}
	framed := inner(box) != box
	if framed {
		chars := look.Chars
		if chars[0] == "" {
			chars = [6]string{"╭", "╮", "╰", "╯", "─", "│"}
		}
		m.frame(set, box, look.Frame, chars)
	}
	c, _ := m.layout(width)
	m.shown(width, height, func(i int, r Rect) {
		if i < 0 {
			for x := range r.Width {
				set(r.X+x, r.Y, "─", look.Frame)
			}
			if framed {
				set(box.X, r.Y, "├", look.Frame)
				set(box.X+box.Width-1, r.Y, "┤", look.Frame)
			}
			return
		}
		style, key := uv.Style{}, look.Key
		if i == m.At {
			style, key = look.Selected, look.SelectedKey
		}
		for x := range r.Width {
			set(r.X+x, r.Y, " ", style)
		}
		m.text(s, r, 1, at(m.Icons, i), style)
		m.text(s, r, 1+c.icon, m.Labels[i], style)
		if k := at(m.Keys, i); c.key > 0 && k != "" {
			m.text(s, r, r.Width-1-m.Method.StringWidth(k), k, key)
		}
	})
}

func (m *Menu) frame(set func(x, y int, text string, style uv.Style), box Rect, frame uv.Style, chars [6]string) {
	right, bottom := box.X+box.Width-1, box.Y+box.Height-1
	for x := box.X + 1; x < right; x++ {
		set(x, box.Y, chars[4], frame)
		set(x, bottom, chars[4], frame)
	}
	for y := box.Y + 1; y < bottom; y++ {
		set(box.X, y, chars[5], frame)
		set(right, y, chars[5], frame)
	}
	set(box.X, box.Y, chars[0], frame)
	set(right, box.Y, chars[1], frame)
	set(box.X, bottom, chars[2], frame)
	set(right, bottom, chars[3], frame)
}

// text writes into the row r from its column x on, as far as it has room.
func (m *Menu) text(s Cells, r Rect, x int, rest string, style uv.Style) {
	for rest != "" {
		text, w := ansi.FirstGraphemeCluster(rest, m.Method)
		if text == "" || x+w > r.Width {
			return
		}
		if w > 0 {
			s.SetCell(r.X+x, r.Y, &uv.Cell{Content: text, Width: w, Style: style})
		}
		x, rest = x+w, rest[len(text):]
	}
}
