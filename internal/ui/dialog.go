package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

const dialogWidth = 56

// dialog is a framed question or list in the middle of the screen. Its first
// button accepts it, as enter does.
type dialog struct {
	title   string
	lines   []string // wrapped to the width, they scroll
	input   *renaming
	buttons []string
	accept  func(*Model)
	lost    func(*Model) bool // its object is gone, nil if it has none
	first   int               // the first line that shows
}

// dialogLayout is where the parts of a dialog are.
type dialogLayout struct {
	box, text, input Rect
	lines            []string
	buttons          []Rect
}

func (d *dialog) layout(m *Model) dialogLayout {
	w := max(min(dialogWidth, m.width), 0)
	var out dialogLayout
	for _, line := range d.lines {
		out.lines = append(out.lines, strings.Split(m.method.Wrap(line, max(w-4, 1), ""), "\n")...)
	}
	extra := 0
	if d.input != nil {
		extra++
	}
	if len(d.buttons) > 0 {
		extra++
		if len(out.lines) > 0 || d.input != nil {
			extra++ // a blank line before them
		}
	}
	h := max(min(len(out.lines)+extra+2, m.height), 0)
	out.box = Rect{(m.width - w) / 2, (m.height - h) / 2, w, h}
	in := out.box
	if w >= 3 && h >= 3 {
		in = Rect{out.box.X + 1, out.box.Y + 1, w - 2, h - 2}
	}
	x, width := min(in.X+1, in.X+in.Width), max(in.Width-2, 0)
	out.text = Rect{x, in.Y, width, max(min(len(out.lines), in.Height-extra), 0)}
	if d.input != nil {
		out.input = Rect{x, in.Y + out.text.Height, width, min(1, in.Height)}
	}
	for _, label := range d.buttons {
		bw := min(len(label)+2, max(in.X+in.Width-x, 0))
		out.buttons = append(out.buttons, Rect{x, in.Y + in.Height - 1, bw, min(1, in.Height)})
		x += bw + min(2, max(in.X+in.Width-x-bw, 0))
	}
	d.first = max(min(d.first, len(out.lines)-out.text.Height), 0)
	return out
}

func (d *dialog) gone(m *Model) bool { return d.lost != nil && d.lost(m) }

func (d *dialog) scroll(m *Model, by int) {
	d.first = max(d.first+by, 0) // layout holds it back at the end
	m.relayout()
}

// press does what button i says.
func (d *dialog) press(m *Model, i int) {
	m.closePopup()
	if i == 0 && d.accept != nil {
		m.client.Ordered(func() {
			if !d.gone(m) {
				d.accept(m)
			}
		})
	}
}

func (d *dialog) key(m *Model, k tea.Key) {
	page := max(d.layout(m).text.Height-1, 1)
	switch {
	case k.Code == tea.KeyEscape:
		m.closePopup()
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter:
		d.press(m, 0)
	case k.Code == tea.KeyUp || k.Code == tea.KeyKpUp:
		d.scroll(m, -1)
	case k.Code == tea.KeyDown || k.Code == tea.KeyKpDown:
		d.scroll(m, 1)
	case k.Code == tea.KeyPgUp || k.Code == tea.KeyKpPgUp:
		d.scroll(m, -page)
	case k.Code == tea.KeyPgDown || k.Code == tea.KeyKpPgDown:
		d.scroll(m, page)
	case d.input != nil:
		d.input.edit(k)
		m.relayout()
	}
}

func (d *dialog) paste(m *Model, text string) {
	if d.input != nil {
		d.input.insert(text)
		m.relayout()
	}
}

func (d *dialog) place(m *Model, add func(Surface, target)) {
	l := d.layout(m)
	add(Surface{ID: "outside", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onOutside})
	add(Surface{ID: "popup", Rect: l.box}, target{kind: onPopup})
	for i, r := range l.buttons {
		add(Surface{ID: "choice:" + strconv.Itoa(i), Rect: r}, target{kind: onItem, row: i})
	}
	add(Surface{ID: "popupclose", Rect: Rect{l.box.X + l.box.Width - 4, l.box.Y, 3, 1}}, target{kind: onOutside})
}

func (d *dialog) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		d.scroll(m, g.Steps)
	case g.Kind == Click && t.kind == onOutside:
		m.closePopup()
	case g.Kind == Click && g.Button == Left && t.kind == onItem:
		d.press(m, t.row)
	}
}

// draw draws the dialog and returns the cursor of its input.
func (d *dialog) draw(m *Model, c *canvas) *tea.Cursor {
	l := d.layout(m)
	c.ClearArea(uv.Rect(l.box.X, l.box.Y, l.box.Width, l.box.Height))
	bold := uv.Style{Attrs: uv.AttrBold}
	if l.box.Width >= 3 && l.box.Height >= 3 {
		drawBox(c, l.box, uv.Style{Fg: focusColor})
		c.line(l.box.X+2, l.box.Y, l.box.Width-7, span{" " + d.title + " ", bold})
		c.line(l.box.X+l.box.Width-4, l.box.Y, 3, span{" × ", bold})
	}
	for i := range l.text.Height {
		c.line(l.text.X, l.text.Y+i, l.text.Width, span{text: l.lines[d.first+i]})
	}
	for i, r := range l.buttons {
		style := bold
		if i == 0 {
			style = activeStyle
		}
		c.line(r.X, r.Y, r.Width, span{" " + d.buttons[i] + " ", style})
	}
	if d.input == nil || l.input.Width < 3 || l.input.Height == 0 {
		return nil
	}
	text, column := d.input.shown(m, l.input.Width-2)
	c.line(l.input.X, l.input.Y, l.input.Width, span{"> ", quietStyle}, span{text: text})
	if x := l.input.X + 2 + column; x < m.width {
		return tea.NewCursor(x, l.input.Y)
	}
	return nil
}
