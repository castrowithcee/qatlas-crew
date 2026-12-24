package ui

import (
	"cmp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	dialogWidth = 56

	// These start and end what stands out in the lines of a dialog. They take no room when a line is wrapped, and
	// clean removes them from foreign text.
	standOut    = "\x0e"
	standOutEnd = "\x0f"
)

// dialog is a framed question or list in the middle of the screen. Its first
// button accepts it. Enter presses the chosen one, the first unless tab or the
// arrows have moved on.
type dialog struct {
	title   string
	aside   string   // quiet words after the title, "" for none
	width   int      // 0 for dialogWidth
	lines   []string // wrapped to the width, they scroll
	note    string   // quiet words below them that stay, "" for none
	input   *renaming
	buttons []string
	accept  func(*Model)
	picks   []func(*Model)    // what each button does instead of accept
	lost    func(*Model) bool // its object is gone, nil if it has none
	under   overlay           // what comes back when it closes, nil for the screen
	first   int               // the first line that shows
	at      int               // the chosen button
}

// dialogLayout is where the parts of a dialog are.
type dialogLayout struct {
	box, text, input Rect
	lines, note      []string
	aside            string // as far as it goes into the title row
	noteAt           int    // the row of the first line of note
	buttons          []Rect
}

func (d *dialog) layout(m *Model) dialogLayout {
	w := max(min(cmp.Or(d.width, dialogWidth), m.width), 0)
	var out dialogLayout
	wrap := func(line string) []string { return strings.Split(m.method.Wrap(line, max(w-4, 1), ""), "\n") }
	out.aside = d.aside
	// Next to the title, the frame and the button that closes take 9 columns.
	if d.aside != "" && m.method.StringWidth(d.title+d.aside)+10 > w {
		out.aside, out.lines = "", append(wrap(d.aside), "")
	}
	for _, line := range d.lines {
		out.lines = append(out.lines, wrap(line)...)
	}
	extra := 0
	if d.note != "" {
		out.note = wrap(d.note)
		extra += len(out.note) + 1 // and a blank line above
	}
	if d.input != nil {
		extra++
	}
	rows := buttonRows(d.buttons, w-4)
	if len(d.buttons) > 0 {
		extra += rows[len(rows)-1] + 1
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
	out.noteAt = out.text.Y + out.text.Height + 1
	row := 0
	for i, label := range d.buttons {
		if rows[i] != row {
			row, x = rows[i], min(in.X+1, in.X+in.Width)
		}
		y := in.Y + in.Height - 1 - (rows[len(rows)-1] - row)
		bw := min(len(label)+2, max(in.X+in.Width-x, 0))
		if y < in.Y {
			bw, y = 0, in.Y
		}
		out.buttons = append(out.buttons, Rect{x, y, bw, min(1, in.Height)})
		x += bw + min(2, max(in.X+in.Width-x-bw, 0))
	}
	d.first = max(min(d.first, len(out.lines)-out.text.Height), 0)
	return out
}

// outstanding splits a line at the signs of what stands out. out says whether its start does, and the result whether
// its end does.
func outstanding(line string, out bool) ([]span, bool) {
	var spans []span
	for {
		sign, style := standOut, uv.Style{}
		if out {
			sign, style = standOutEnd, look.Current().Accent
		}
		text, rest, found := strings.Cut(line, sign)
		spans = append(spans, span{text, style})
		if !found {
			return spans, out
		}
		line, out = rest, !out
	}
}

// buttonRows is the row of every button, those that do not fit going below.
func buttonRows(labels []string, width int) []int {
	rows := make([]int, len(labels))
	row, x := 0, 0
	for i, l := range labels {
		if x > 0 && x+len(l)+2 > width {
			row, x = row+1, 0
		}
		rows[i], x = row, x+len(l)+4
	}
	return rows
}

// main is the button of the action the dialog is about: the first that does
// something.
func (d *dialog) main() int {
	for i, run := range d.picks {
		if run != nil {
			return i
		}
	}
	return 0
}

func (d *dialog) gone(m *Model) bool { return d.lost != nil && d.lost(m) }

func (d *dialog) scroll(m *Model, by int) {
	d.first = max(d.first+by, 0) // layout holds it back at the end
	m.relayout()
}

func (d *dialog) close(m *Model) {
	m.pop = d.under
	m.relayout()
}

// press does what button i says.
func (d *dialog) press(m *Model, i int) {
	d.close(m)
	run := d.accept
	switch {
	case d.picks != nil:
		run = d.picks[i]
	case i != 0:
		run = nil
	}
	if run != nil {
		m.client.Ordered(func() {
			if !d.gone(m) {
				run(m)
			}
		})
	}
}

func (d *dialog) key(m *Model, k tea.Key) {
	page := max(d.layout(m).text.Height-1, 1)
	switch {
	case k.Code == tea.KeyEscape:
		d.close(m)
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter:
		d.press(m, d.at)
	case d.moveChoice(k):
		m.relayout()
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

// moveChoice takes the keys that go from one button to the next. In a text
// input the arrows belong to the text.
func (d *dialog) moveChoice(k tea.Key) bool {
	by := 0
	switch {
	case k.Code == tea.KeyTab && k.Mod&tea.ModShift != 0, k.Code == tea.KeyLeft && d.input == nil:
		by = -1
	case k.Code == tea.KeyTab, k.Code == tea.KeyRight && d.input == nil:
		by = 1
	}
	if by == 0 || len(d.buttons) == 0 {
		return false
	}
	d.at = (d.at + by + len(d.buttons)) % len(d.buttons)
	return true
}

func (d *dialog) paste(m *Model, text string) {
	if d.input != nil {
		d.input.Insert(text)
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
		d.close(m)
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
		drawBox(c, l.box, look.Current().Focus)
		title := []span{{" " + d.title + " ", bold}}
		if l.aside != "" {
			title = append(title, span{l.aside + " ", look.Current().Quiet})
		}
		c.line(l.box.X+2, l.box.Y, l.box.Width-7, title...)
		c.line(l.box.X+l.box.Width-4, l.box.Y, 3, span{" × ", look.Current().Button})
	}
	out := false // what stands out may go on in the next line
	for i, line := range l.lines[:min(d.first+l.text.Height, len(l.lines))] {
		var spans []span
		spans, out = outstanding(line, out)
		if i >= d.first {
			c.line(l.text.X, l.text.Y+i-d.first, l.text.Width, spans...)
		}
	}
	d.drawFoot(c, l)
	if d.input == nil || l.input.Width < 3 || l.input.Height == 0 {
		return nil
	}
	text, column := d.input.shown(m, l.input.Width-2)
	var style uv.Style
	if d.input.IsSelected() {
		style.Attrs = uv.AttrReverse
	}
	c.line(l.input.X, l.input.Y, l.input.Width, span{"> ", look.Current().Quiet}, span{text, style})
	if x := l.input.X + 2 + column; x < m.width {
		return tea.NewCursor(x, l.input.Y)
	}
	return nil
}

// drawFoot draws the note below the text and the buttons.
func (d *dialog) drawFoot(c *canvas, l dialogLayout) {
	for i, line := range l.note {
		if y := l.noteAt + i; y < l.box.Y+l.box.Height-1 {
			c.line(l.text.X, y, l.text.Width, span{line, look.Current().Quiet})
		}
	}
	main := d.main()
	for i, r := range l.buttons {
		style := look.Current().Button
		if i == main {
			style = look.Current().ButtonAccent
		}
		if i == d.at && i != main { // the keyboard is elsewhere
			style.Underline = uv.UnderlineSingle
		}
		c.line(r.X, r.Y, r.Width, span{" " + d.buttons[i] + " ", style})
	}
}
