package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Parts of a scrolling content with fields and buttons, for the form of a
// snippet and the page of its values.

// formPart is one piece of the content. r counts from the left of the view and
// from the first row of the content.
type formPart struct {
	key   string // "" for what only shows
	r     Rect
	draw  func(c *canvas, r Rect) *tea.Cursor
	field *renaming // what is typed into, nil for a button
	act   func()    // what a button does
	below int       // rows under it that belong to it, such as its message
}

// partBuild lays the parts of a content out from the top.
type partBuild struct {
	m     *Model
	focus string // the key of the part with the keyboard
	width int
	y     int
	parts []formPart
}

// formChip is a button of a row of them.
type formChip struct {
	key, label string
	style      uv.Style
	act        func()
}

func (b *partBuild) line(spans ...span) {
	b.parts = append(b.parts, formPart{r: Rect{0, b.y, b.width, 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
		c.line(r.X, r.Y, r.Width, spans...)
		return nil
	}})
	b.y++
}

func (b *partBuild) label(text string) { b.line(span{text, look.Current().Quiet}) }

// spanAt puts text at column x of the row that is being laid out.
func (b *partBuild) spanAt(x int, text string, style uv.Style) {
	if x >= b.width {
		return
	}
	width := min(b.m.method.StringWidth(text), b.width-x)
	b.parts = append(b.parts, formPart{r: Rect{x, b.y, width, 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
		c.line(r.X, r.Y, r.Width, span{text, style})
		return nil
	}})
}

func (b *partBuild) input(key string, in *renaming, x, width, height int, hint string) {
	m, focused := b.m, b.focus == key
	b.parts = append(b.parts, formPart{key: key, field: in, r: Rect{x, b.y, width, height},
		draw: func(c *canvas, r Rect) *tea.Cursor { return m.drawField(c, r, in, hint, focused) }})
}

func (b *partBuild) button(chip formChip, x, width int) {
	style, focused := chip.style, b.focus == chip.key
	if focused {
		style.Underline = uv.UnderlineSingle
	}
	b.parts = append(b.parts, formPart{key: chip.key, act: chip.act, r: Rect{x, b.y, width, 1},
		draw: func(c *canvas, r Rect) *tea.Cursor {
			c.line(r.X, r.Y, r.Width, span{chip.label, style})
			return nil
		}})
}

// chips sets buttons beside each other in as many rows as they need.
func (b *partBuild) chips(chips []formChip) {
	var widths []int
	for _, chip := range chips {
		widths = append(widths, b.m.method.StringWidth(chip.label))
	}
	at, rows := flow(widths, 0, b.y, b.width, 1)
	top := b.y
	for i, chip := range chips {
		b.y = at[i].Y
		b.button(chip, at[i].X, at[i].Width)
	}
	b.y = top + rows
}

// pick is a button of a choice, which shows whether it is chosen.
func pick(key, label string, on bool, act func()) formChip {
	chip := formChip{key: key, label: " ○ " + label + " ", style: look.Current().Button, act: act}
	if on {
		chip.label, chip.style = " ● "+label+" ", look.Current().Selected
		chip.style.Attrs |= uv.AttrBold
	}
	return chip
}

// shownPart is where r of the content is on the screen when the view starts at
// its row top, empty if it has scrolled away.
func shownPart(view Rect, top int, r Rect) Rect {
	y0, y1 := max(r.Y-top, 0), min(r.Y+r.Height-top, view.Height)
	if y1 <= y0 {
		return Rect{}
	}
	return Rect{view.X + r.X, view.Y + y0, r.Width, y1 - y0}
}

// keepInView is the first row that shows of total rows in a view of height. With
// follow it keeps the part with the keyboard in sight.
func keepInView(parts []formPart, focus string, follow bool, top, height, total int) int {
	i := slices.IndexFunc(parts, func(p formPart) bool { return p.key == focus })
	if follow && i >= 0 {
		r := parts[i].r
		// The label above it stays in sight.
		top = max(min(top, r.Y-1), r.Y+r.Height+parts[i].below-height)
		top = min(top, r.Y)
	}
	return max(min(top, total-height), 0)
}

// placeParts adds the surfaces of the parts that can have the keyboard.
func placeParts(add func(Surface, target), prefix string, view Rect, top int, parts []formPart) {
	for _, p := range parts {
		if r := shownPart(view, top, p.r); r.Height > 0 && p.key != "" {
			add(Surface{ID: prefix + p.key, Rect: r}, target{kind: onItem, action: p.key})
		}
	}
}

// drawParts draws what shows of the parts and returns the cursor.
func drawParts(c *canvas, view Rect, top int, parts []formPart) (cursor *tea.Cursor) {
	for _, p := range parts {
		if r := shownPart(view, top, p.r); r.Height > 0 && p.draw != nil {
			if at := p.draw(c, r); at != nil {
				cursor = at
			}
		}
	}
	return cursor
}

// drawScrollMark marks in the column beside view how far it has scrolled.
func drawScrollMark(c *canvas, view Rect, top, total int) {
	height := view.Height
	if total <= height || height <= 0 {
		return
	}
	size := max(height*height/total, 1)
	at := top * (height - size) / (total - height)
	for y := range size {
		c.line(view.X+view.Width, view.Y+at+y, 1, span{"┃", look.Current().Quiet})
	}
}
