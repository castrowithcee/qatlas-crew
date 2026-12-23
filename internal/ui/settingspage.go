package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	settingsWidth  = 96
	settingsHeight = 30
	settingsNav    = 18
	settingsClose  = " esc Close "
)

// settingsPage is the window of the settings: sections on the left and their settings on the right. In the narrow
// view it fills the screen and the sections are a list that opens.
type settingsPage struct {
	path    string
	file    config.File
	section int
	at      int // the control that has the keyboard
	first   int // the first line that shows
	grab    int // where the thumb of the scrollbar was taken
	picking bool
	editing string // the key whose value is typed
	input   renaming
	note    string // why the last change was not made

	agents []api.Integration // of the section Integrations, nil until the server has answered
}

// settingsLine is a line of the content with what can be clicked in it.
type settingsLine struct {
	spans []span
	hits  []settingsHit
	input bool // the typed value
}

type settingsHit struct{ x, width, control int }

type settingsLayout struct {
	box, close, selector, body, rule, note Rect
	button                                 Rect   // Close, only in the wide view
	sections                               []Rect // empty while the list of the narrow view is closed
	items                                  []settingsItem
	controls                               []settingsControl // of all items, in order
	lines                                  []settingsLine
	notes                                  []string
}

func (p *settingsPage) layout(m *Model) settingsLayout {
	var l settingsLayout
	if m.narrow() {
		p.layoutNarrow(m, &l)
	} else {
		p.layoutWide(m, &l)
	}
	if p.note != "" { // it grows upwards over the content
		l.notes = strings.Split(m.method.Wrap(p.note, max(l.note.Width, 1), ""), "\n")
		grow := min(len(l.notes)-1, l.body.Height)
		l.note.Y -= grow
		l.note.Height += grow
		l.body.Height -= grow
	}
	l.items = settingsSections[p.section].items(m, p)
	p.content(m, &l)
	for _, it := range l.items {
		l.controls = append(l.controls, it.controls...)
	}
	p.at = max(min(p.at, len(l.controls)-1), 0)
	p.first = max(min(p.first, len(l.lines)-l.body.Height), 0)
	return l
}

func (p *settingsPage) layoutWide(m *Model, l *settingsLayout) {
	w, h := min(settingsWidth, m.width), min(settingsHeight, m.height)
	l.box = Rect{(m.width - w) / 2, (m.height - h) / 2, w, h}
	l.close = Rect{l.box.X + w - 4, l.box.Y, 3, 1}
	inner := max(h-3, 0) // the frame and the note
	for i := range min(len(settingsSections), inner) {
		l.sections = append(l.sections, Rect{l.box.X + 1, l.box.Y + 1 + i, min(settingsNav, max(w-2, 0)), 1})
	}
	l.body = Rect{l.box.X + settingsNav + 3, l.box.Y + 1, max(w-settingsNav-4, 0), inner}
	button := min(len(settingsClose), max(w-4, 0))
	l.button = Rect{l.box.X + w - 2 - button, l.box.Y + h - 2, button, min(1, h)}
	l.note = Rect{l.box.X + 2, l.button.Y, max(w-5-button, 0), l.button.Height}
}

func (p *settingsPage) layoutNarrow(m *Model, l *settingsLayout) {
	l.box = Rect{0, 0, m.width, m.height}
	l.close = closeArea(m.width)
	l.selector = Rect{0, 1, m.width, 1}
	y := 2
	if p.picking {
		for range settingsSections {
			l.sections = append(l.sections, Rect{0, y, m.width, 1})
			y++
		}
	}
	l.rule = Rect{0, y, m.width, 1}
	l.note = Rect{1, max(m.height-1, 0), max(m.width-2, 0), 1}
	l.body = Rect{1, y + 1, max(m.width-1, 0), max(m.height-y-2, 0)}
}

// content makes the lines of the items. The last column of the body is left to the scrollbar.
func (p *settingsPage) content(m *Model, l *settingsLayout) {
	width := max(l.body.Width-1, 1)
	wrap := func(text string, style uv.Style) {
		for _, s := range strings.Split(m.method.Wrap(text, width, ""), "\n") {
			l.lines = append(l.lines, settingsLine{spans: []span{{s, style}}})
		}
	}
	for _, problem := range p.file.Problems {
		wrap(clean(problem.Error(), false), uv.Style{})
	}
	if p.file.Blocked != "" && settingsSections[p.section].load == nil {
		if len(p.file.Problems) == 0 {
			wrap(clean(p.file.Blocked, false), uv.Style{})
		}
		l.items = nil
		return
	}
	control := 0
	for _, it := range l.items {
		switch {
		case it.state != "":
			l.lines = append(l.lines, settingsLine{spans: []span{
				{m.method.Truncate(it.label, width, "…"), uv.Style{Attrs: uv.AttrBold}}, {"  " + it.state, look.Current().Quiet}}})
		case it.label != "":
			wrap(it.label, uv.Style{Attrs: uv.AttrBold})
		}
		if it.key != "" && it.key == p.editing {
			text, _ := p.input.shown(m, max(width-2, 1))
			l.lines = append(l.lines, settingsLine{spans: []span{{"> ", look.Current().Quiet}, {text: text}}, input: true})
			control += len(it.controls)
		} else if len(it.controls) > 0 {
			control = p.controlLines(m, l, it.controls, control, width)
		}
		if it.hint != "" {
			wrap(it.hint, look.Current().Quiet)
		}
		l.lines = append(l.lines, settingsLine{})
	}
}

// controlLines puts the controls side by side, those that do not fit below. first is the number of the first one.
func (p *settingsPage) controlLines(m *Model, l *settingsLayout, controls []settingsControl, first, width int) int {
	line, x := settingsLine{}, 0
	for i, c := range controls {
		label := " " + m.method.Truncate(c.label, max(width-2, 1), "…") + " "
		w := m.method.StringWidth(label)
		if x > 0 && x+w > width {
			l.lines, line, x = append(l.lines, line), settingsLine{}, 0
		}
		style := look.Current().Button
		if c.on {
			style = look.Current().ButtonAccent
		}
		if first+i == p.at {
			style.Underline = uv.UnderlineSingle
		}
		line.spans = append(line.spans, span{label, style}, span{text: " "})
		line.hits = append(line.hits, settingsHit{x, w, first + i})
		x += w + 1
	}
	l.lines = append(l.lines, line)
	return first + len(controls)
}

func (p *settingsPage) gone(*Model) bool { return false }

func (p *settingsPage) scroll(m *Model, by int) {
	p.first = max(p.first+by, 0) // layout holds it back at the end
	m.relayout()
}

func (p *settingsPage) show(m *Model, section int) {
	n := len(settingsSections)
	p.section, p.picking = (section+n)%n, false
	p.at, p.first, p.editing, p.note = 0, 0, "", ""
	if load := settingsSections[p.section].load; load != nil {
		load(m, p)
	}
	m.relayout()
}

// focus gives a control the keyboard and scrolls it into view.
func (p *settingsPage) focus(m *Model, control int) {
	p.at = control
	l := p.layout(m)
	for y, line := range l.lines {
		for _, h := range line.hits {
			if h.control == p.at {
				// One line above, for the label.
				p.first = max(min(p.first, y-1), y-l.body.Height+1, 0)
			}
		}
	}
	m.relayout()
}

// step is the first control of the item before or after the one with the keyboard. Items without controls are skipped.
func (l settingsLayout) step(at, by int) int {
	var starts []int
	item, n := 0, 0
	for _, it := range l.items {
		if len(it.controls) == 0 {
			continue
		}
		if at >= n {
			item = len(starts)
		}
		starts = append(starts, n)
		n += len(it.controls)
	}
	if len(starts) == 0 {
		return 0
	}
	return starts[max(min(item+by, len(starts)-1), 0)]
}

func (p *settingsPage) run(m *Model, control int) {
	l := p.layout(m)
	if control < len(l.controls) {
		p.at, p.editing = control, ""
		l.controls[control].run(m, p)
		m.relayout()
	}
}

func (p *settingsPage) edit(m *Model, key, text string) {
	p.editing, p.note = key, ""
	p.input = renaming{text: []rune(text), pos: len([]rune(text))}
	m.relayout()
}

// typedKey takes a key while a value is typed.
func (p *settingsPage) typedKey(m *Model, k tea.Key) {
	done, commit := p.input.edit(k)
	switch {
	case commit:
		p.commit(m)
	case done:
		p.editing, p.note = "", ""
	}
	m.relayout()
}

func (p *settingsPage) commit(m *Model) {
	now := p.file.Value(p.editing)
	value := settingValue(now, string(p.input.text))
	if value == now || m.saveSetting(p, p.editing, value) {
		p.editing = ""
	}
}

func (p *settingsPage) key(m *Model, k tea.Key) {
	if p.editing != "" {
		p.typedKey(m, k)
		return
	}
	l := p.layout(m)
	switch k.Code {
	case tea.KeyEscape:
		if p.picking {
			p.picking = false
			m.relayout()
		} else {
			m.closePopup()
		}
	case tea.KeyTab:
		by := 1
		if k.Mod&tea.ModShift != 0 {
			by = -1
		}
		p.show(m, p.section+by)
	case tea.KeyEnter, tea.KeyKpEnter, tea.KeySpace:
		p.run(m, p.at)
	case tea.KeyLeft, tea.KeyKpLeft:
		p.focus(m, max(p.at-1, 0))
	case tea.KeyRight, tea.KeyKpRight:
		p.focus(m, p.at+1)
	case tea.KeyUp, tea.KeyKpUp:
		p.focus(m, l.step(p.at, -1))
	case tea.KeyDown, tea.KeyKpDown:
		p.focus(m, l.step(p.at, 1))
	case tea.KeyPgUp, tea.KeyKpPgUp:
		p.scroll(m, -max(l.body.Height-1, 1))
	case tea.KeyPgDown, tea.KeyKpPgDown:
		p.scroll(m, max(l.body.Height-1, 1))
	}
}

func (p *settingsPage) paste(m *Model, text string) {
	if p.editing != "" {
		p.input.insert(text)
		m.relayout()
	}
}

func (l settingsLayout) bar(first int) (scrollbar, Rect) {
	hidden := len(l.lines) - l.body.Height
	r := Rect{l.body.X + l.body.Width - 1, l.body.Y, 1, l.body.Height}
	return makeScrollbar(len(l.lines), l.body.Height, hidden-first, r.Height), r
}

func (p *settingsPage) place(m *Model, add func(Surface, target)) {
	l := p.layout(m)
	add(Surface{ID: "outside", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onOutside})
	add(Surface{ID: "popup", Rect: l.box}, target{kind: onPopup})
	add(Surface{ID: "popupclose", Rect: l.close}, target{kind: onOutside})
	if l.button.Height > 0 {
		add(Surface{ID: "settingsclose", Rect: l.button}, target{kind: onOutside})
	}
	if l.selector.Height > 0 {
		add(Surface{ID: "settingspick", Rect: l.selector}, target{kind: onItem, action: "pick"})
	}
	for i, r := range l.sections {
		add(Surface{ID: "section:" + strconv.Itoa(i), Rect: r}, target{kind: onItem, action: "section", row: i})
	}
	for y := range max(min(len(l.lines)-p.first, l.body.Height), 0) {
		for _, h := range l.lines[p.first+y].hits {
			at := Rect{l.body.X + h.x, l.body.Y + y, h.width, 1}
			add(Surface{ID: "setting:" + strconv.Itoa(h.control), Rect: at},
				target{kind: onItem, action: "control", row: h.control})
		}
	}
	if len(l.lines) > l.body.Height {
		_, r := l.bar(p.first)
		add(Surface{ID: "settingsbar", Rect: r}, target{kind: onItem, action: "bar"})
	}
}

func (p *settingsPage) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		p.scroll(m, g.Steps)
	case t.kind == onItem && t.action == "bar":
		p.drag(m, g)
	case !clicked(g):
	case t.kind == onOutside:
		m.closePopup()
	case t.action == "pick":
		p.picking = !p.picking
		m.relayout()
	case t.action == "section":
		p.show(m, t.row)
	case t.action == "control":
		p.run(m, t.row)
	}
}

func (p *settingsPage) drag(m *Model, g Gesture) {
	l := p.layout(m)
	bar, r := l.bar(p.first)
	if offset, ok := bar.drag(g, r.Y, &p.grab); ok {
		p.first = len(l.lines) - l.body.Height - offset
		m.relayout()
	}
}

func (p *settingsPage) draw(m *Model, c *canvas) *tea.Cursor {
	l := p.layout(m)
	c.ClearArea(uv.Rect(l.box.X, l.box.Y, l.box.Width, l.box.Height))
	if m.narrow() {
		p.drawNarrowHead(m, c, l)
	} else {
		p.drawFrame(c, l)
	}
	for i, r := range l.sections {
		style := uv.Style{}
		if i == p.section {
			style = look.Current().Selected
		}
		c.line(r.X, r.Y, r.Width, span{m.pad(" "+settingsSections[i].name, r.Width), style})
	}
	for i := range min(len(l.notes), l.note.Height) {
		c.line(l.note.X, l.note.Y+i, l.note.Width, span{l.notes[i], look.Current().Mode})
	}
	return p.drawBody(m, c, l)
}

func (p *settingsPage) drawFrame(c *canvas, l settingsLayout) {
	if l.box.Width < 3 || l.box.Height < 3 {
		return
	}
	bold := uv.Style{Attrs: uv.AttrBold}
	drawBox(c, l.box, look.Current().Focus)
	c.line(l.box.X+2, l.box.Y, l.box.Width-7,
		span{" Settings ", bold}, span{"saved to config.yaml at once ", look.Current().Quiet})
	c.line(l.close.X, l.close.Y, l.close.Width, span{" × ", look.Current().Button})
	c.line(l.button.X, l.button.Y, l.button.Width, span{settingsClose, look.Current().Button})
	for y := l.body.Y; y < l.body.Y+l.body.Height && l.box.Width > settingsNav+4; y++ {
		c.line(l.box.X+settingsNav+1, y, 1, span{"│", look.Current().Quiet})
	}
}

func (p *settingsPage) drawNarrowHead(m *Model, c *canvas, l settingsLayout) {
	c.line(0, 0, l.box.Width, span{" Settings", uv.Style{Attrs: uv.AttrBold}})
	c.line(l.close.X, l.close.Y, l.close.Width, span{closeSwitch, look.Current().Button})
	arrow := " ▾"
	if p.picking {
		arrow = " ▴"
	}
	c.line(l.selector.X, l.selector.Y, l.selector.Width,
		span{m.pad(" "+settingsSections[p.section].name+arrow, l.selector.Width), look.Current().Button})
	c.rule(l.rule, look.Current().Quiet)
}

func (p *settingsPage) drawBody(m *Model, c *canvas, l settingsLayout) *tea.Cursor {
	var cursor *tea.Cursor
	for y := range max(min(len(l.lines)-p.first, l.body.Height), 0) {
		line := l.lines[p.first+y]
		c.line(l.body.X, l.body.Y+y, max(l.body.Width-1, 0), line.spans...)
		if line.input {
			_, column := p.input.shown(m, max(l.body.Width-3, 1))
			cursor = tea.NewCursor(l.body.X+2+column, l.body.Y+y)
		}
	}
	if len(l.lines) > l.body.Height && l.body.Height > 0 {
		bar, r := l.bar(p.first)
		bar.draw(c, r.X, r.Y, false)
	}
	return cursor
}
