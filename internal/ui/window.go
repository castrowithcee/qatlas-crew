package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	windowClose = " × "
	windowHead  = 2 // the title and the line below it
	fieldRows   = 2 // a field and the line below it
)

// popupWindow is what every window over the screen looks like: the title, what manages the content and × above a line, the
// content, and below it at the right what confirms and cancels. The content belongs to who opens it.
type popupWindow struct {
	title  string
	aside  string // quiet words after the title
	width  int
	rows   int  // of the content, which the window fits
	height int  // of the whole window instead of rows
	fills  bool // takes the whole narrow view, without a border

	manage  []windowButton // in the head
	buttons []windowButton // in the foot
}

// windowButton is an action of a window. It never names its key.
type windowButton struct {
	label   string
	surface string // the id of its surface
	target  target
	main    bool // what the window is about: in the accent and last
	cancel  bool // only closes the window: first
	chosen  bool // has the keyboard
}

// windowLayout is where the parts of a window are.
type windowLayout struct {
	popupWindow
	box, head, close, rule Rect
	content                Rect
	border                 bool
	manageAt, buttonsAt    []Rect   // of manage and buttons
	managed                []string // the labels of manage with their icons
}

func (w popupWindow) full(m *Model) bool { return w.fills && m.narrow() }

// room is the width of the content.
func (w popupWindow) room(m *Model) int {
	if w.full(m) {
		return max(m.width-2, 0)
	}
	return max(min(w.width, m.width)-4, 0)
}

func buttonWidths(m *Model, buttons []windowButton) (widths []int) {
	for _, b := range buttons {
		widths = append(widths, m.method.StringWidth(b.label)+2)
	}
	return widths
}

// footOrder lists the buttons from left to right: what cancels, the other actions and at last the main one. They are
// given with the most important one first.
func footOrder(buttons []windowButton) []int {
	place := func(i int) int {
		switch b := buttons[i]; {
		case b.main:
			return 2
		case b.cancel:
			return 0
		}
		return 1
	}
	var order []int
	for i := range buttons {
		order = append(order, i)
	}
	slices.Reverse(order)
	slices.SortStableFunc(order, func(a, b int) int { return place(a) - place(b) })
	return order
}

func (w popupWindow) layout(m *Model) windowLayout {
	l := windowLayout{popupWindow: w}
	foot, footHeight := w.foot(m)
	l.box = w.box(m, footHeight)
	in := l.box
	// On a very low screen the content needs the rows of the border.
	if l.border = !w.full(m) && l.box.Width >= 3 && l.box.Height > footHeight+3; l.border {
		in = Rect{in.X + 1, in.Y + 1, in.Width - 2, in.Height - 2}
	}
	shown := min(footHeight, max(in.Height-1, 0))
	left := max(in.Height-1-shown, 0)
	rule, gap := 0, 0
	if left > 1 {
		rule = 1
	}
	if shown > 0 && w.height == 0 && left-rule > 1 {
		gap = 1
	}
	x, room := in.X+min(1, in.Width), max(in.Width-2, 0)
	l.close = Rect{in.X + max(in.Width-len([]rune(windowClose)), 0), in.Y, min(len([]rune(windowClose)), in.Width), min(1, in.Height)}
	l.rule = Rect{x, in.Y + 1, room, rule}
	l.content = Rect{x, in.Y + 1 + rule, room, left - rule - gap}
	l.placeHead(m, x)
	for _, r := range foot {
		// Where not all rows fit, the last one stays, with the main action.
		if r.X, r.Y = r.X+x, r.Y+in.Y+in.Height-footHeight; r.Y <= in.Y {
			r = Rect{}
		}
		l.buttonsAt = append(l.buttonsAt, r)
	}
	return l
}

func (w popupWindow) box(m *Model, foot int) Rect {
	if w.full(m) {
		return Rect{0, 0, m.width, m.height}
	}
	height := w.height
	if height == 0 {
		height = w.rows + windowHead + 2
		if foot > 0 {
			height += foot + 1
		}
	}
	width, height := max(min(w.width, m.width), 0), max(min(height, m.height), 0)
	return Rect{(m.width - width) / 2, (m.height - height) / 2, width, height}
}

// foot sets the buttons at the right of as many rows as they need, from the first one on.
func (w popupWindow) foot(m *Model) (at []Rect, rows int) {
	order, widths, room := footOrder(w.buttons), buttonWidths(m, w.buttons), w.room(m)
	var ordered []int
	for _, i := range order {
		ordered = append(ordered, widths[i])
	}
	flowed, rows := flow(ordered, 0, 0, room, 1)
	end := make([]int, rows)
	for _, r := range flowed {
		end[r.Y] = r.X + r.Width
	}
	at = make([]Rect, len(w.buttons))
	for n, r := range flowed {
		r.X += room - end[r.Y]
		at[order[n]] = r
	}
	return at, rows
}

// placeHead puts what manages the content beside ×, and the title where there is room left.
func (l *windowLayout) placeHead(m *Model, x int) {
	var widths []int
	var actions []look.Action
	for _, b := range l.manage {
		text := look.Labeled(m.iconStyles(), b.label)
		l.managed = append(l.managed, text)
		widths = append(widths, m.method.StringWidth(text)+2)
		actions = append(actions, look.Action{Label: b.label})
	}
	if look.Observe != nil && len(actions) > 0 {
		look.Observe(actions)
	}
	end := l.close.X
	if len(widths) > 0 {
		at := end - 1
		for _, w := range widths {
			at -= w + 1
		}
		end = max(at, x)
		at = end + 1
		for _, w := range widths {
			l.manageAt = append(l.manageAt, Rect{at, l.close.Y, max(min(w, l.close.X-at), 0), l.close.Height})
			at += w + 1
		}
	}
	l.head = Rect{x, l.close.Y, max(end-x, 0), l.close.Height}
}

// place adds the surfaces every window has. Those of the content follow.
func (l windowLayout) place(m *Model, add func(Surface, target)) {
	add(Surface{ID: "outside", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onOutside})
	add(Surface{ID: "popup", Rect: l.box}, target{kind: onPopup})
	for i, b := range l.manage {
		add(Surface{ID: b.surface, Rect: l.manageAt[i]}, b.tipped())
	}
	for i, b := range l.buttons {
		add(Surface{ID: b.surface, Rect: l.buttonsAt[i]}, b.tipped())
	}
	add(Surface{ID: "popupclose", Rect: l.close}, target{kind: onOutside})
}

// draw clears the window and draws all but its content.
func (l windowLayout) draw(m *Model, c *canvas) {
	t := look.Current()
	c.ClearArea(uv.Rect(l.box.X, l.box.Y, l.box.Width, l.box.Height))
	if l.border {
		drawBox(c, l.box, t.Focus)
	}
	c.rule(l.rule, t.Frame)
	if l.head.Height > 0 {
		c.line(l.head.X, l.head.Y, l.head.Width, span{l.title, uv.Style{Attrs: uv.AttrBold}}, span{" " + l.aside, t.Quiet})
		c.line(l.close.X, l.close.Y, l.close.Width, span{text: windowClose})
	}
	for i, r := range l.manageAt {
		style := t.Button
		if l.manage[i].chosen {
			style.Underline = uv.UnderlineSingle
		}
		c.line(r.X, r.Y, r.Width, span{" " + l.managed[i] + " ", style})
		m.markIcons(c, r, look.IconNames()...)
	}
	for i, r := range l.buttonsAt {
		b, style := l.buttons[i], t.Button
		switch {
		case b.main:
			style = t.ButtonAccent
		case b.chosen:
			style.Underline = uv.UnderlineSingle
		}
		c.line(r.X, r.Y, r.Width, span{" " + b.label + " ", style})
	}
}

// drawField draws an input as a filled row with a line below it, which is in the accent while the field has the
// keyboard. Then it returns the cursor. hint shows in an empty field.
func (m *Model) drawField(c *canvas, r Rect, in *renaming, hint string, focused bool) *tea.Cursor {
	if r.Height <= 0 || r.Width < 3 {
		return nil
	}
	t, room := look.Current(), r.Width-2
	style, quiet, below := t.Field, t.Quiet, t.Quiet
	quiet.Bg = t.Field.Bg
	c.line(r.X, r.Y, r.Width, span{strings.Repeat(" ", r.Width), style})
	column := m.drawInput(c, Rect{r.X + 1, r.Y, room, 1}, &in.Line, style, focused)
	if in.String() == "" {
		c.line(r.X+1, r.Y, room, span{hint, quiet})
	}
	if focused {
		below = uv.Style{Fg: t.Accent.Fg}
	}
	if r.Height > 1 {
		c.line(r.X, r.Y+1, r.Width, span{strings.Repeat("▔", r.Width), below})
	}
	if x := r.X + 1 + column; focused && x < m.width {
		return tea.NewCursor(x, r.Y)
	}
	return nil
}

// fieldHeight is the height of a field in a window that needs need rows and has have: the line below it goes first.
func fieldHeight(have, need int) int {
	if have < need {
		return 1
	}
	return fieldRows
}

func splitLines(s string) []string { return strings.Split(s, "\n") }

func wrapped(m *Model, text string, width int) []string {
	return splitLines(m.method.Wrap(text, max(width, 1), ""))
}
