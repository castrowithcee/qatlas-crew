package ui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	settingsWidth  = 100
	settingsHeight = 30
	settingsNav    = 18
)

// settingsPage is the window of the settings: sections on the left and their settings on the right. In the narrow
// view it fills the screen and the sections are a list that opens.
type settingsPage struct {
	path    string
	file    config.File
	section int
	at      int // the control that has the keyboard
	// inSources says that the panel of the snippet sources has it instead.
	inSources bool
	// inSearch says that the search field has it. query is what is typed there and hits what matches it.
	inSearch bool
	query    renaming
	hits     map[string]bool
	pressed  Rect // where the last control that ran shows
	first    int  // the first line that shows
	picking  bool
	editing  string // the key whose value is typed
	input    renaming
	note     string // why the last change was not made
	level    look.Level
	noteKey  string // the setting the note is about, "" for none

	list      string // the key whose list is open
	listFirst int    // the first choice that shows
	listRows  int    // that showed last
	reveal    bool   // the list scrolls to the value in effect

	agents []api.Integration // of the section Integrations, nil until the server has answered
}

// settingsLine is a line of the content with what can be clicked in it.
type settingsLine struct {
	spans []span
	hits  []settingsHit
	input bool // the typed value, which also takes the next line
	said  messageRow
}

type settingsHit struct{ x, width, control int }

type settingsLayout struct {
	windowLayout
	search               Rect
	selector, body, note Rect
	divider              Rect   // between the sections and the settings
	panel                Rect   // of the snippet sources, above the body
	sections             []Rect // empty while the list of the narrow view is closed
	items                []settingsItem
	controls             []settingsControl // of all items, in order
	lines                []settingsLine
	notes                []messageRow // below the content, about no setting
	list                 settingsList
}

func (p *settingsPage) layout(m *Model) settingsLayout {
	w := popupWindow{title: "Settings", aside: "saved at once", width: settingsWidth, height: settingsHeight, fills: true}
	l := settingsLayout{windowLayout: w.layout(m)}
	in := l.content
	l.note = Rect{in.X, in.Y + max(in.Height-1, 0), in.Width, min(1, in.Height)}
	in.Height = max(in.Height-1, 0)
	in = p.layoutSearch(in, &l)
	if m.narrow() {
		p.layoutNarrow(in, &l)
	} else {
		p.layoutWide(in, &l)
	}
	if p.searching() {
		l.items = p.found(m)
	} else {
		l.items = settingsSections[p.section].items(m, p)
	}
	if p.note != "" && !p.noteAtItem(l.items) { // it grows upwards over the content
		l.notes = m.messageRows(p.level, l.note.Width, p.note)
		grow := min(len(l.notes)-1, l.body.Height)
		l.note.Y -= grow
		l.note.Height += grow
		l.body.Height -= grow
	}
	p.content(m, &l)
	if p.snippets() {
		p.splitSources(&l)
	}
	for _, it := range l.items {
		l.controls = append(l.controls, it.controls...)
	}
	p.at = max(min(p.at, len(l.controls)-1), 0)
	p.first = max(min(p.first, len(l.lines)-l.body.Height), 0)
	p.layoutList(m, &l)
	return l
}

func (p *settingsPage) layoutWide(in Rect, l *settingsLayout) {
	nav := min(settingsNav, in.Width)
	for i := range min(len(settingsSections), in.Height) {
		l.sections = append(l.sections, Rect{in.X, in.Y + i, nav, 1})
	}
	l.divider = Rect{in.X + nav, in.Y, min(1, in.Width-nav), in.Height + l.note.Height} // down to the frame
	// The scrollbar is beside the content.
	l.body = Rect{in.X + nav + 2, in.Y, max(in.Width-nav-1, 0), in.Height}
}

func (p *settingsPage) layoutNarrow(in Rect, l *settingsLayout) {
	l.selector = Rect{in.X, in.Y, in.Width, min(1, in.Height)}
	y := 1
	if p.picking {
		for range min(len(settingsSections), max(in.Height-1, 0)) {
			l.sections = append(l.sections, Rect{in.X, in.Y + y, in.Width, 1})
			y++
		}
	}
	l.divider = Rect{in.X, in.Y + y, in.Width, min(1, max(in.Height-y, 0))}
	l.body = Rect{in.X, in.Y + y + 1, in.Width + 1, max(in.Height-y-1, 0)}
}

func (p *settingsPage) gone(*Model) bool { return false }

func (p *settingsPage) scroll(m *Model, by int) {
	p.first = max(p.first+by, 0) // layout holds it back at the end
	m.relayout()
}

func (p *settingsPage) show(m *Model, section int) {
	n := len(settingsSections)
	p.section, p.picking = (section+n)%n, false
	p.at, p.first, p.editing, p.note, p.list, p.inSources = 0, 0, "", "", "", false
	p.query, p.inSearch, p.hits = renaming{}, false, nil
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

// controlRect is where a control shows, empty if it is scrolled away.
func (p *settingsPage) controlRect(l settingsLayout, control int) Rect {
	for y := range max(min(len(l.lines)-p.first, l.body.Height), 0) {
		for _, h := range l.lines[p.first+y].hits {
			if h.control == control {
				return Rect{l.body.X + h.x, l.body.Y + y, h.width, 1}
			}
		}
	}
	return Rect{}
}

func (p *settingsPage) run(m *Model, control int) {
	l := p.layout(m)
	if control < len(l.controls) {
		if p.pressed = p.controlRect(l, control); p.pressed.Width == 0 {
			p.focus(m, control)
			p.pressed = p.controlRect(p.layout(m), control)
		}
		p.at, p.editing = control, ""
		l.controls[control].run(m, p)
		m.relayout()
	}
}

func (p *settingsPage) edit(m *Model, key, text string) {
	p.editing, p.note = key, ""
	p.input = newRenaming(text)
	m.relayout()
}

// typedKey takes a key while a value is typed.
func (p *settingsPage) typedKey(m *Model, k tea.Key, l settingsLayout) {
	if p.revealTyped(m, l) && (k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter) {
		return
	}
	before := p.input.String()
	done, commit := p.input.edit(m, k)
	if p.input.String() != before {
		p.note = "" // what is typed now was not refused
	}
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
	value := settingValue(now, p.input.String())
	if value == now || m.saveSetting(p, p.editing, value) {
		p.editing = ""
		return
	}
	p.showNote(m)
}

// say notes why something did not happen, at the setting key or, with "", at none.
func (p *settingsPage) say(level look.Level, key, note string) {
	p.level, p.noteKey, p.note = level, key, note
}

// noteAtItem reports that the note has a setting among items to stand at.
func (p *settingsPage) noteAtItem(items []settingsItem) bool {
	return p.noteKey != "" && slices.ContainsFunc(items, func(it settingsItem) bool { return it.key == p.noteKey })
}

// showNote scrolls the message at a setting into view.
func (p *settingsPage) showNote(m *Model) {
	l := p.layout(m)
	for y, line := range l.lines {
		if line.said.text != "" && p.noteAtItem(l.items) {
			p.first = max(p.first, y-l.body.Height+1)
		}
	}
	m.relayout()
}

func (p *settingsPage) key(m *Model, k tea.Key) {
	if p.searchTakes(m, k) {
		return
	}
	l := p.layout(m)
	if p.editing != "" {
		p.typedKey(m, k, l)
		return
	}
	if p.partKey(m, k, l) {
		return
	}
	switch k.Code {
	case tea.KeyEscape:
		p.escape(m)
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
		if to := l.step(p.at, -1); to != p.at {
			p.focus(m, to)
		} else {
			p.focusSearch(m)
		}
	case tea.KeyDown, tea.KeyKpDown:
		p.focus(m, l.step(p.at, 1))
	case tea.KeyPgUp, tea.KeyKpPgUp:
		p.scroll(m, -max(l.body.Height-1, 1))
	case tea.KeyPgDown, tea.KeyKpPgDown:
		p.scroll(m, max(l.body.Height-1, 1))
	}
}

// revealControl brings the control with the keyboard back into view for a key that would act on it, and reports whether it was
// out of it.
func (p *settingsPage) revealControl(m *Model, l settingsLayout, k tea.Key) bool {
	switch k.Code {
	case tea.KeyEnter, tea.KeyKpEnter, tea.KeySpace, tea.KeyLeft, tea.KeyKpLeft, tea.KeyRight, tea.KeyKpRight,
		tea.KeyUp, tea.KeyKpUp, tea.KeyDown, tea.KeyKpDown:
	default:
		return false
	}
	if p.at >= len(l.controls) || l.body.Height == 0 || p.controlRect(l, p.at).Width > 0 {
		return false
	}
	p.focus(m, p.at)
	return true
}

// revealTyped scrolls the typed value back into view and reports whether it was out of it.
func (p *settingsPage) revealTyped(m *Model, l settingsLayout) bool {
	y := slices.IndexFunc(l.lines, func(line settingsLine) bool { return line.input })
	if y < 0 || l.body.Height == 0 || !outOfView(y, p.first, l.body.Height) {
		return false
	}
	p.first = max(min(p.first, y-1), y-l.body.Height+1, 0)
	m.relayout()
	return true
}

// partKey gives the key to the open list or the panel of the snippet sources, if one takes it, else it may only bring
// the control with the keyboard back into view.
func (p *settingsPage) partKey(m *Model, k tea.Key, l settingsLayout) bool {
	if l.list.open() {
		p.listKey(m, k, l.list)
		return true
	}
	return p.snippets() && p.sourcesKey(m, k) || p.revealControl(m, l, k)
}

func (p *settingsPage) paste(m *Model, text string) {
	if p.inSearch {
		p.query.Insert(text)
		p.search(m)
	} else if p.editing != "" {
		p.input.Insert(text)
		p.note = ""
		m.relayout()
	} else if p.inSources && m.sources.open {
		m.sources.panel.Paste(text)
		m.relayout()
	}
}

func (p *settingsPage) bars(m *Model) []Bar {
	l := p.layout(m)
	if l.list.open() {
		return p.listBar(m, l.list)
	}
	return rowBar(l.body, len(l.lines), p.first, func(top int) {
		p.first = top
		m.relayout()
	})
}

func (p *settingsPage) place(m *Model, add func(Surface, target)) {
	l := p.layout(m)
	l.place(m, add)
	if l.panel.Height > 0 {
		add(Surface{ID: "sources", Rect: l.panel}, target{kind: onItem, action: "sources"})
		p.placeSourceTips(m, l.panel, add)
	}
	add(Surface{ID: "settingsearch", Rect: l.search},
		target{kind: onItem, action: "search", tip: "Search all settings (ctrl+f)"})
	if l.selector.Height > 0 {
		add(Surface{ID: "settingspick", Rect: l.selector}, target{kind: onItem, action: "pick", tip: "Choose a section of the settings"})
	}
	for i, r := range l.sections {
		add(Surface{ID: "section:" + strconv.Itoa(i), Rect: r}, target{kind: onItem, action: "section", row: i})
	}
	for y := range max(min(len(l.lines)-p.first, l.body.Height), 0) {
		if l.lines[p.first+y].input {
			placeField(add, p.field(l, y))
		}
		for _, h := range l.lines[p.first+y].hits {
			at := Rect{l.body.X + h.x, l.body.Y + y, h.width, 1}
			add(Surface{ID: "setting:" + strconv.Itoa(h.control), Rect: at},
				target{kind: onItem, action: "control", row: h.control, tip: l.controlTip(h.control)})
		}
	}
	if l.list.open() {
		l.list.place(m, add)
	}
}

// field is where the typed value is, at line y of the body.
func (p *settingsPage) field(l settingsLayout, y int) Rect {
	return Rect{l.body.X, l.body.Y + y, max(l.body.Width-1, 0), min(fieldRows, l.body.Height-y)}
}

func (p *settingsPage) gesture(m *Model, t target, g Gesture) {
	if l := p.layout(m); l.list.open() {
		p.listGesture(m, t, g, l.list)
		return
	}
	switch {
	case t.action == "sources":
		p.sourcesGesture(m, g)
	case g.Kind == WheelStep && !g.Sideways:
		p.scroll(m, g.Steps*wheelRows)
	case t.action == actField && m.fieldGesture(&p.input, g):
		m.relayout()
	case t.action == "search":
		p.searchGesture(m, g)
	case !clicked(g):
	case t.kind == onOutside:
		m.closePopup()
	case t.action == "pick":
		p.picking = !p.picking
		m.relayout()
	case t.action == "section":
		p.show(m, t.row)
	case t.action == "control":
		p.inSources, p.inSearch = false, false
		if m.sources.open {
			m.sources.panel.SetFocused(false)
		}
		p.run(m, t.row)
	}
}

func (p *settingsPage) draw(m *Model, c *canvas) *tea.Cursor {
	l := p.layout(m)
	l.windowLayout.draw(m, c)
	if m.narrow() {
		p.drawSelector(m, c, l)
	} else {
		for y := range l.divider.Height {
			c.line(l.divider.X, l.divider.Y+y, l.divider.Width, span{"│", look.Current().Quiet})
		}
	}
	cursor := p.drawSearch(m, c, l)
	for i, r := range l.sections {
		style := uv.Style{}
		if i == p.section && !p.searching() {
			style = look.Current().Selected
		}
		c.line(r.X, r.Y, r.Width, span{m.pad(" "+settingsSections[i].name, r.Width), style})
	}
	for i := range min(len(l.notes), l.note.Height) {
		m.drawMessageRow(c, l.note.X, l.note.Y+i, l.note.Width, l.notes[i])
	}
	p.drawSources(m, c, l.panel)
	if typed := p.drawBody(m, c, l); typed != nil {
		cursor = typed
	}
	if l.list.open() {
		p.drawList(m, c, l.list)
	}
	return cursor
}

func (p *settingsPage) drawSelector(m *Model, c *canvas, l settingsLayout) {
	arrow := " ▾"
	if p.picking {
		arrow = " ▴"
	}
	if l.selector.Height > 0 {
		c.line(l.selector.X, l.selector.Y, l.selector.Width,
			span{m.pad(" "+settingsSections[p.section].name+arrow, l.selector.Width), look.Current().Button})
	}
	c.rule(l.divider, look.Current().Quiet)
}

func (p *settingsPage) drawBody(m *Model, c *canvas, l settingsLayout) *tea.Cursor {
	var cursor *tea.Cursor
	width := max(l.body.Width-1, 0)
	for y := range max(min(len(l.lines)-p.first, l.body.Height), 0) {
		line := l.lines[p.first+y]
		if line.input {
			cursor = m.drawField(c, p.field(l, y), &p.input, "", true)
		} else if line.said.text != "" {
			m.drawMessageRow(c, l.body.X, l.body.Y+y, width, line.said)
		} else if len(line.spans) > 0 {
			c.line(l.body.X, l.body.Y+y, width, line.spans...)
		}
	}
	m.markIcons(c, l.body, look.IconNames()...)
	return cursor
}
