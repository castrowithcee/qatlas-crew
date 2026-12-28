package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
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
	problem string         // why the input has to be typed again, said below it
	options *dialogOptions // a choice below the input, nil for none
	buttons []string
	tips    []string // of the buttons that buttonTips does not know
	accept  func(*Model)
	picks   []func(*Model)    // what each button does instead of accept
	refused func(*Model)      // what closing it without an answer does, nil for nothing
	link    string            // the address the line with linkMark opens
	lost    func(*Model) bool // its object is gone, nil if it has none
	under   overlay           // what comes back when it closes, nil for the screen
	first   int               // the first line that shows
	at      int               // the chosen button
	// stays is for a window that shows something: its buttons leave it open, and its main one is that which closes it.
	stays bool
	warns bool // the first line is a warning
	// whole is for content that has to be read: its scrolling is marked, and the
	// first button goes on to its end before it accepts.
	whole bool

	Selection
	onNote bool // the selection is in the note, not in the lines
}

// dialogLayout is where the parts of a dialog are.
type dialogLayout struct {
	windowLayout
	text, input    Rect
	options        Rect
	lines, note    []string
	problem        []messageRow
	seps, noteSeps []string // what stands before each of them in the text
	noteAt         int      // the row of the first line of note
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
		at := target{kind: onItem, row: i}
		if i < len(d.tips) {
			at.tip = d.tips[i]
		}
		out = append(out, windowButton{label: label, surface: "choice:" + strconv.Itoa(i), target: at,
			main: i == main, cancel: d.closes(i) && i != main, chosen: i == d.at})
	}
	return out
}

func (d *dialog) layout(m *Model) dialogLayout {
	var out dialogLayout
	w := d.window(m)
	if w.aside != d.aside {
		out.wrap(m, d.aside, w.room(m))
		out.wrap(m, "", w.room(m))
	}
	for _, line := range d.lines {
		out.wrap(m, line, w.room(m))
	}
	extra := 0
	if d.note != "" {
		out.note = wrapped(m, d.note, w.room(m))
		out.noteSeps = WrapSeps(d.note, out.note)
		extra += len(out.note) + 1 // and a blank line above
	}
	if d.input != nil {
		extra += fieldRows
	}
	out.problem = m.messageRows(look.LevelWarning, w.room(m), d.problem)
	extra += len(out.problem)
	extra += d.options.rows()
	w.rows = len(out.lines) + extra
	out.windowLayout = w.layout(m)
	in := out.content
	out.text = Rect{in.X, in.Y, in.Width, max(min(len(out.lines), in.Height-extra), 0)}
	out.noteAt = in.Y + out.text.Height + 1
	if d.input != nil {
		out.input = Rect{in.X, in.Y + out.text.Height, in.Width, min(fieldRows, in.Height-out.text.Height)}
		out.noteAt += fieldRows
	}
	out.noteAt += len(out.problem)
	if d.options != nil {
		out.options = Rect{in.X, out.input.Y + out.input.Height + 1, in.Width, 1}
		out.noteAt += d.options.rows()
	}
	d.first = max(min(d.first, len(out.lines)-out.text.Height), 0)
	return out
}

var unmarked = strings.NewReplacer(standOut, "", standOutEnd, "", ruleMark, "", linkMark, "")

func (l *dialogLayout) wrap(m *Model, line string, width int) {
	pieces := wrapped(m, line, width)
	l.lines = append(l.lines, pieces...)
	plain := make([]string, len(pieces))
	for i, p := range pieces {
		plain[i] = unmarked.Replace(p)
	}
	if line == ruleMark {
		l.seps = append(l.seps, "") // no line of the text
		return
	}
	l.seps = append(l.seps, WrapSeps(unmarked.Replace(line), plain)...)
}

// selectable is the text of the dialog that the mouse selects, its note or the lines above.
func (d *dialog) selectable(m *Model) Text {
	area := func() TextArea {
		l := d.layout(m)
		rows, seps, at, top := l.lines, l.seps, l.text, d.first
		if d.onNote {
			shown := max(min(len(l.note), l.content.Y+l.content.Height-l.noteAt), 0)
			rows, seps, at, top = l.note, l.noteSeps, Rect{l.text.X, l.noteAt, l.text.Width, shown}, 0
		}
		return TextArea{Area: at, Top: top, Len: len(rows), Width: m.method.StringWidth, Row: func(i int) TextRow {
			return TextRow{X: at.X, Text: unmarked.Replace(rows[i]), Sep: seps[i]}
		}}
	}
	if d.onNote {
		return Text{Area: area}
	}
	return Text{Area: area, Scroll: func(by int) { d.scroll(m, by) }}
}

// startRow is the row of the screen where a gesture began.
func startRow(g Gesture) int {
	_, y := g.Origin()
	return y + g.Y - g.LY
}

// selects takes the gestures that select the text of the dialog.
func (d *dialog) selects(m *Model, g Gesture) bool {
	if g.Kind == DoubleClick || g.Kind == DragStart {
		d.onNote = d.note != "" && startRow(g) >= d.layout(m).noteAt
	}
	return d.Gesture(d.selectable(m), g, g.X, g.Y)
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
// something, or that closes it if it stays, -1 if none does.
func (d *dialog) main() int {
	for i := range d.buttons {
		if d.closes(i) == d.stays {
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

// refuse closes the dialog without an answer.
func (d *dialog) refuse(m *Model) {
	d.close(m)
	if d.refused != nil {
		d.refused(m)
	}
}

// press does what button i says.
func (d *dialog) press(m *Model, i int) {
	if d.stays && !d.closes(i) {
		d.at = i
		d.picks[i](m)
		m.relayout()
		return
	}
	if d.whole && i == 0 {
		if l := d.layout(m); d.first+l.text.Height < len(l.lines) {
			d.scroll(m, max(l.text.Height-1, 1))
			return
		}
	}
	d.close(m)
	run := d.accept
	switch {
	case d.picks != nil:
		run = d.picks[i]
	case i != 0:
		run = nil
	}
	if run == nil {
		run = d.refused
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
		d.refuse(m)
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter:
		d.press(m, d.at)
	case d.moveChoice(k):
		m.relayout()
	case d.options.key(k):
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
	d.options.place(m, l.options, add)
}

func (d *dialog) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		d.scroll(m, g.Steps*wheelRows)
	case t.action == actField && m.fieldGesture(d.input, g):
		m.relayout()
	case d.selects(m, g):
		m.dirty = true
	case t.action == actOption:
		d.options.click(m, t.row, g)
	case t.action == actLink:
		if g.Kind == Click && g.Button == Left {
			m.follow(d.link)
		}
	case g.Kind == Click && t.kind == onOutside:
		d.refuse(m)
	case g.Kind == Click && g.Button == Left && t.kind == onItem:
		d.press(m, t.row)
	}
}

// draw draws the dialog and returns the cursor of its input.
func (d *dialog) draw(m *Model, c *canvas) *tea.Cursor {
	l := d.layout(m)
	l.draw(m, c)
	d.drawLines(c, l)
	if d.warns {
		m.markIcons(c, l.text, icons.Warning)
	}
	if d.whole {
		drawScrollMark(c, l.text, d.first, len(l.lines))
	}
	for i, line := range l.note {
		if y := l.noteAt + i; y < l.content.Y+l.content.Height {
			c.line(l.text.X, y, l.text.Width, span{line, look.Current().Quiet})
		}
	}
	for i, row := range l.problem {
		if y := l.input.Y + l.input.Height + i; y < l.content.Y+l.content.Height {
			m.drawMessageRow(c, l.text.X, y, l.text.Width, row)
		}
	}
	d.options.draw(m, c, l.options)
	markText(c, d.Marked())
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
		case i == 0 && d.warns:
			drawStyled(c, Rect{l.text.X, y, l.text.Width, 1}, look.Styles().Render(tui.StyleWarn, line))
		case line == ruleMark:
			c.rule(Rect{l.text.X, y, l.text.Width, 1}, look.Current().Frame)
		default:
			c.line(l.text.X, y, l.text.Width, spans...)
		}
	}
}
