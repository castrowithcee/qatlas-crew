package ui

import (
	"cmp"
	"slices"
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

	// A line of a dialog that is ruleMark alone is drawn as a line across, and one that starts with linkMark opens
	// the address of the dialog on a click.
	ruleMark = "\x10"
	linkMark = "\x11"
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
	link    string            // the address the line with linkMark opens
	lost    func(*Model) bool // its object is gone, nil if it has none
	under   overlay           // what comes back when it closes, nil for the screen
	first   int               // the first line that shows
	at      int               // the chosen button
}

// dialogLayout is where the parts of a dialog are.
type dialogLayout struct {
	windowLayout
	text, input Rect
	lines, note []string
	noteAt      int // the row of the first line of note
}

// window is the window of the dialog without the height of its content.
func (d *dialog) window(m *Model) popupWindow {
	w := popupWindow{title: d.title, aside: d.aside, width: cmp.Or(d.width, dialogWidth), fills: d.width > 0, buttons: d.windowButtons()}
	if d.aside != "" && m.method.StringWidth(d.title+" "+d.aside+windowClose) > w.room(m) {
		w.aside = ""
	}
	return w
}

func (d *dialog) windowButtons() (out []windowButton) {
	main := d.main()
	for i, label := range d.buttons {
		out = append(out, windowButton{label: label, surface: "choice:" + strconv.Itoa(i), target: target{kind: onItem, row: i},
			main: i == main, cancel: d.closes(i), chosen: i == d.at})
	}
	return out
}

func (d *dialog) layout(m *Model) dialogLayout {
	var out dialogLayout
	w := d.window(m)
	if w.aside != d.aside {
		out.lines = append(wrapped(m, d.aside, w.room(m)), "")
	}
	for _, line := range d.lines {
		out.lines = append(out.lines, wrapped(m, line, w.room(m))...)
	}
	extra := 0
	if d.note != "" {
		out.note = wrapped(m, d.note, w.room(m))
		extra += len(out.note) + 1 // and a blank line above
	}
	if d.input != nil {
		extra += fieldRows
	}
	w.rows = len(out.lines) + extra
	out.windowLayout = w.layout(m)
	in := out.content
	out.text = Rect{in.X, in.Y, in.Width, max(min(len(out.lines), in.Height-extra), 0)}
	out.noteAt = in.Y + out.text.Height + 1
	if d.input != nil {
		out.input = Rect{in.X, in.Y + out.text.Height, in.Width, min(fieldRows, in.Height-out.text.Height)}
		out.noteAt += fieldRows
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

// main is the button of the action the dialog is about: the first that does
// something, -1 if none does.
func (d *dialog) main() int {
	for i := range d.buttons {
		if !d.closes(i) {
			return i
		}
	}
	return -1
}

// closes reports that button i only closes the dialog.
func (d *dialog) closes(i int) bool {
	if d.picks != nil {
		return d.picks[i] == nil
	}
	return i != 0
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
		d.input.edit(m, k)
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
	order := footOrder(d.windowButtons())
	d.at = order[(slices.Index(order, d.at)+by+len(order))%len(order)]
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
	l.place(m, add)
	d.placeLink(l, add)
	if d.input != nil {
		placeField(add, l.input)
	}
}

func (d *dialog) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		d.scroll(m, g.Steps)
	case t.action == actField && m.fieldGesture(d.input, g):
		m.relayout()
	case t.action == actLink:
		if g.Kind == Click && g.Button == Left {
			m.follow(d.link)
		}
	case g.Kind == Click && t.kind == onOutside:
		d.close(m)
	case g.Kind == Click && g.Button == Left && t.kind == onItem:
		d.press(m, t.row)
	}
}

// draw draws the dialog and returns the cursor of its input.
func (d *dialog) draw(m *Model, c *canvas) *tea.Cursor {
	l := d.layout(m)
	l.draw(c)
	d.drawLines(c, l)
	for i, line := range l.note {
		if y := l.noteAt + i; y < l.content.Y+l.content.Height {
			c.line(l.text.X, y, l.text.Width, span{line, look.Current().Quiet})
		}
	}
	if d.input == nil {
		return nil
	}
	return m.drawField(c, l.input, d.input, "", true)
}

const actLink = "link"

func (d *dialog) placeLink(l dialogLayout, add func(Surface, target)) {
	for i := d.first; i < min(d.first+l.text.Height, len(l.lines)); i++ {
		if strings.HasPrefix(l.lines[i], linkMark) {
			at := Rect{l.text.X, l.text.Y + i - d.first, l.text.Width, 1}
			add(Surface{ID: actLink, Rect: at}, target{kind: onItem, action: actLink})
		}
	}
}

func (d *dialog) drawLines(c *canvas, l dialogLayout) {
	out := false // what stands out may go on in the next line
	for i, line := range l.lines[:min(d.first+l.text.Height, len(l.lines))] {
		var spans []span
		if label, ok := strings.CutPrefix(line, linkMark); ok {
			spans = []span{{label, look.Current().Accent}}
		} else if line != ruleMark {
			spans, out = outstanding(line, out)
		}
		switch y := l.text.Y + i - d.first; {
		case i < d.first:
		case line == ruleMark:
			c.rule(Rect{l.text.X, y, l.text.Width, 1}, look.Current().Frame)
		default:
			c.line(l.text.X, y, l.text.Width, spans...)
		}
	}
}
