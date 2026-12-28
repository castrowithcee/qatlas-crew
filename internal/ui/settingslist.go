package ui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const listHeight = 15 // most rows of an open list, its border included

// settingsList is the open list of a setting. It stays while values are tried, until a click beside it, esc or enter.
type settingsList struct {
	key       string
	choices   []settingChoice // empty while no list is open
	now       int             // the choice in effect, -1 for none of them
	box, rows Rect
	border    bool
}

func (s settingsList) open() bool { return len(s.choices) > 0 }

func (p *settingsPage) openList(m *Model, key string) {
	p.list, p.listFirst, p.reveal = key, 0, true
	p.editing, p.note = "", ""
	m.relayout()
}

func (p *settingsPage) closeList(m *Model) {
	p.list = ""
	m.relayout()
}

// layoutList places the list below the field of its setting, or above where there is more room, and scrolls the page
// so that the field stays in view.
func (p *settingsPage) layoutList(m *Model, l *settingsLayout) {
	if p.list == "" {
		return
	}
	control := slices.IndexFunc(l.controls, func(c settingsControl) bool { return c.kind == listControl && c.key == p.list })
	if control < 0 {
		p.list = "" // the file cannot be used anymore
		return
	}
	var anchor Rect
	for y, line := range l.lines {
		for _, h := range line.hits {
			if h.control == control {
				p.first = max(min(p.first, y), y-l.body.Height+1, 0)
				anchor = Rect{l.body.X + h.x, l.body.Y + y - p.first, h.width, 1}
			}
		}
	}
	s := settingsList{key: p.list, choices: l.controls[control].choices}
	now := p.file.Value(p.list)
	s.now = slices.IndexFunc(s.choices, func(c settingChoice) bool { return c.value == now })
	s.box, s.rows, s.border = choicesPlace(m, anchor, s.choices)
	if p.reveal || s.rows.Height != p.listRows {
		at := max(s.now, 0)
		p.listFirst = max(min(p.listFirst, at), at-s.rows.Height+1)
		p.reveal, p.listRows = false, s.rows.Height
	}
	p.listFirst = max(min(p.listFirst, len(s.choices)-s.rows.Height), 0)
	l.list = s
}

// choicesPlace is where a list at anchor goes. It never leaves the screen.
func choicesPlace(m *Model, anchor Rect, choices []settingChoice) (box, rows Rect, border bool) {
	width := 0
	for _, c := range choices {
		width = max(width, m.method.StringWidth(c.label))
	}
	// The border, the mark of the value in effect, a space at both ends and the scrollbar.
	width = max(min(max(width+7, anchor.Width), m.width), 0)
	height := min(len(choices)+2, listHeight, m.height)
	below, above := m.height-anchor.Y-1, anchor.Y
	if side := max(below, above); side >= 3 {
		height = min(height, side)
	}
	y := anchor.Y + 1
	if height > below {
		y = anchor.Y - height
	}
	box = Rect{max(min(anchor.X+anchor.Width-width, m.width-width), 0), max(min(y, m.height-height), 0), width, height}
	if border = box.Width >= 3 && box.Height >= 3; border {
		return box, Rect{box.X + 1, box.Y + 1, box.Width - 2, box.Height - 2}, true
	}
	return box, box, false
}

// choose takes a value at once. The list stays open.
func (p *settingsPage) choose(m *Model, s settingsList, i int) {
	if i < 0 || i >= len(s.choices) {
		return
	}
	p.reveal = true
	if value := s.choices[i].value; value != p.file.Value(s.key) {
		m.saveSetting(p, s.key, value)
	}
	m.relayout()
}

func (p *settingsPage) listKey(m *Model, k tea.Key, s settingsList) {
	last, page := len(s.choices)-1, max(s.rows.Height-1, 1)
	if k.Code != tea.KeyEscape && s.now >= 0 && outOfView(s.now, p.listFirst, s.rows.Height) {
		p.reveal = true // the wheel has taken the value out of sight: the key only brings it back
		m.relayout()
		return
	}
	switch k.Code {
	case tea.KeyEscape, tea.KeyEnter, tea.KeyKpEnter:
		p.closeList(m)
	case tea.KeyUp, tea.KeyKpUp:
		p.choose(m, s, max(s.now-1, 0))
	case tea.KeyDown, tea.KeyKpDown:
		p.choose(m, s, min(s.now+1, last))
	case tea.KeyPgUp, tea.KeyKpPgUp:
		p.choose(m, s, max(s.now-page, 0))
	case tea.KeyPgDown, tea.KeyKpPgDown:
		p.choose(m, s, min(s.now+page, last))
	case tea.KeyHome, tea.KeyKpHome:
		p.choose(m, s, 0)
	case tea.KeyEnd, tea.KeyKpEnd:
		p.choose(m, s, last)
	}
}

// place lays the list over the window. What is beside it only closes the list.
func (s settingsList) place(m *Model, add func(Surface, target)) {
	add(Surface{ID: "listaway", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onItem, action: "shut"})
	add(Surface{ID: "list", Rect: s.box}, target{kind: onPopup})
	for y := range s.rows.Height {
		add(Surface{ID: "choice:" + strconv.Itoa(y), Rect: Rect{s.rows.X, s.rows.Y + y, s.rows.Width, 1}},
			target{kind: onItem, action: "choice", row: y})
	}
}

func (p *settingsPage) listGesture(m *Model, t target, g Gesture, s settingsList) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		before := p.listFirst
		p.listFirst = max(p.listFirst+g.Steps*wheelRows, 0) // layout holds it back at the end
		p.layout(m)
		if p.listFirst == before { // the list is at its end, so the page goes on
			p.first = max(p.first+g.Steps*wheelRows, 0)
		}
		m.relayout()
	case !clicked(g):
	case t.action == "shut":
		p.closeList(m)
	case t.action == "choice":
		p.choose(m, s, p.listFirst+t.row)
	}
}

func (p *settingsPage) listBar(m *Model, s settingsList) []Bar {
	return rowBar(s.rows, len(s.choices), p.listFirst, func(top int) {
		p.listFirst = top
		m.relayout()
	})
}

func (p *settingsPage) drawList(m *Model, c *canvas, s settingsList) {
	t := look.Current()
	c.ClearArea(uv.Rect(s.box.X, s.box.Y, s.box.Width, s.box.Height))
	if s.border {
		drawBox(c, s.box, t.Focus)
	}
	width := beside(s.rows, len(s.choices)).Width
	for y := range max(min(len(s.choices)-p.listFirst, s.rows.Height), 0) {
		i := p.listFirst + y
		mark, style := "  ", uv.Style{}
		if i == s.now {
			mark, style = "● ", t.Selected
		}
		c.line(s.rows.X, s.rows.Y+y, width, span{m.pad(" "+mark+s.choices[i].label, width), style})
	}
}
