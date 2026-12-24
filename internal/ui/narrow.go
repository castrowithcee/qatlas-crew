// The narrow view follows herdr (src/client/shell/mobile.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// narrowHead is the most rows the narrow view takes beside the terminal.
	narrowHead = 2
	// switchWidth is the width of the button that opens the switcher, and
	// backWidth that of the way back from an area.
	switchWidth = 10
	backWidth   = 12

	switchLabel = " ≡ switch "
	newLabel    = " ↑ switch " // while there is a newer version
	backLabel   = " ‹ Terminal "
)

// narrowLimit is the widest terminal that gets the narrow view.
func (s *Sidebar) narrowLimit() int {
	if s.Narrow == nil {
		return config.DefaultNarrowWidth
	}
	return s.Narrow()
}

// narrow reports that the single column view shows.
func (m *Model) narrow() bool { return m.width > 0 && m.width <= m.side.narrowLimit() }

// narrowArrange is arrange for the narrow view. An open area covers the panes
// and needs only one row above it.
func narrowArrange(width, height int, full, open bool) layout {
	if full {
		return layout{panes: Rect{0, 0, width, height}}
	}
	head := min(narrowHead, height)
	l := layout{head: Rect{0, 0, width, head}, panes: Rect{0, head, width, height - head}}
	if open {
		l.head.Height = min(1, height)
		l.area = Rect{0, l.head.Height, width, height - l.head.Height}
	}
	return l
}

// followNarrow keeps what the wide view shows in the tab row or a badge usable
// after the terminal got narrow.
func (m *Model) followNarrow() {
	if !m.narrow() {
		return
	}
	if m.mode.kind != noMode {
		m.full = false // the buttons of the mode are in the head
	}
	if r := m.rename; r != nil && m.pop == nil {
		m.rename = nil
		m.renameTabDialog(r)
	}
}

// renameTabDialog edits the name of a tab where there is no tab row.
func (m *Model) renameTabDialog(input *renaming) {
	id := input.tab
	sp, t := m.tab(id)
	if t == nil {
		return
	}
	before := TabName(sp, t)
	m.pop = &dialog{
		title: "Rename tab", input: input, buttons: []string{"Save", "Cancel"},
		lost: func(m *Model) bool { _, t := m.tab(id); return t == nil },
		accept: func(m *Model) {
			if name := strings.TrimSpace(string(input.text)); name != "" && name != before {
				m.client.Act(api.MethodTabRename, api.Rename{ID: id, Name: name})
			}
		},
	}
}

func (m *Model) switchText() string {
	if m.side.newVersion() != "" {
		return newLabel
	}
	return switchLabel
}

// headButton is something to tap in the head.
type headButton struct {
	id, label string
	at        Rect
	target    target
}

// modeButtons are the keys of copy and resize mode to tap, by row.
var modeButtons = map[modeKind][2][]struct{ label, key string }{
	copyModeOn: {
		{{" ← ", "left"}, {" ↓ ", "down"}, {" ↑ ", "up"}, {" → ", "right"},
			{" pg↑ ", "pgup"}, {" pg↓ ", "pgdown"}, {" |← ", "home"}, {" →| ", "end"}},
		{{" select ", "v"}, {" lines ", "V"}, {" copy ", "y"}, {" exit ", "q"}},
	},
	resizeModeOn: {
		{{" ← ", "left"}, {" ↓ ", "down"}, {" ↑ ", "up"}, {" → ", "right"}},
		{{" done ", "esc"}},
	},
}

// headButtons are those of the head in l.
func (m *Model) headButtons(l layout) []headButton {
	h := l.head
	if h.Height == 0 {
		return nil
	}
	switch {
	case m.shownArea() != nil:
		sw := min(switchWidth, h.Width)
		return []headButton{
			{"back", backLabel, Rect{h.X, h.Y, min(backWidth, h.Width-sw), 1}, target{kind: onBack}},
			{"switch", m.switchText(), Rect{h.X + h.Width - sw, h.Y, sw, 1}, target{kind: onSwitch}},
		}
	case m.mode.kind != noMode:
		return m.modeHead(h)
	}
	return []headButton{{"switch", "", h, target{kind: onSwitch}}}
}

func (m *Model) modeHead(h Rect) []headButton {
	var out []headButton
	for row, keys := range modeButtons[m.mode.kind] {
		if row >= h.Height || row == 0 && m.mode.search != nil {
			continue
		}
		x := h.X
		for _, k := range keys {
			w := min(m.method.StringWidth(k.label), h.X+h.Width-x)
			if w < 3 {
				break
			}
			out = append(out, headButton{"mode:" + k.key, k.label, Rect{x, h.Y + row, w, 1}, target{kind: onModeKey, action: k.key}})
			x += w + 1
		}
	}
	return out
}

func (m *Model) placeHead(l layout, add func(Surface, target)) {
	for _, b := range m.headButtons(l) {
		add(Surface{ID: b.id, Rect: b.at}, b.target)
	}
}

// headGesture handles what is tapped in the head.
func (m *Model) headGesture(t target, g Gesture) {
	if !clicked(g) {
		return
	}
	m.client.Ordered(func() {
		switch t.kind {
		case onSwitch:
			m.openSwitcher()
		case onBack:
			m.toTerminal()
		case onModeKey:
			m.modeTap(t.action)
		}
	})
}

// modeTap is a key of copy or resize mode that was tapped.
func (m *Model) modeTap(key string) {
	switch {
	case m.mode.kind == noMode:
	case key == "q" || key == "esc":
		m.leaveMode()
	default:
		m.mode.search = nil
		m.modeKey(tea.Key{}, key)
		m.relayout()
	}
}

func (m *Model) drawHead(c *canvas, l layout) {
	h := l.head
	if h.Height == 0 {
		return
	}
	for y := range h.Height {
		c.text(h.X, h.Y+y, h.Width, strings.Repeat(" ", h.Width), uv.Style{})
	}
	switch {
	case m.shownArea() != nil:
		title := m.method.Truncate(clean(m.shownArea().Title(), false), maxTabName, "…")
		c.line(h.X+backWidth+1, h.Y, h.Width-backWidth-switchWidth-2, span{title, look.Current().Head})
	case m.mode.kind != noMode:
		m.drawModeNote(c, h)
	default:
		m.drawStatus(c, h)
	}
	for _, b := range m.headButtons(l) {
		if b.label != "" {
			c.line(b.at.X, b.at.Y, b.at.Width, span{b.label, look.Current().Button})
		}
	}
}

func (m *Model) drawModeNote(c *canvas, h Rect) {
	switch {
	case m.mode.search != nil:
		sign := "/"
		if m.mode.backward {
			sign = "?"
		}
		c.line(h.X, h.Y, h.Width, span{" " + sign + clean(*m.mode.search, false) + "_", look.Current().Mode})
	case h.Height > 1:
		text := strings.TrimSpace(m.mode.counter())
		if m.mode.missed {
			text = "not found"
		}
		if w := m.method.StringWidth(text); w > 0 {
			c.line(h.X+h.Width-w, h.Y+1, w, span{text, look.Current().Mode})
		}
	}
}

// drawStatus draws the space, the tab, the agents and the button.
func (m *Model) drawStatus(c *canvas, h Rect) {
	w := max(h.Width-switchWidth-1, 0)
	if sp, tab := m.client.Tab(); tab != nil {
		text := " " + clean(sp.Name, false)
		for _, g := range sp.Groups {
			if g.ID == tab.Group {
				text += " · " + clean(g.Name, false)
			}
		}
		where := " · " + m.tabLabel(sp, tab)
		if n := len(sp.Tabs); n > 1 {
			where += " " + strconv.Itoa(slices.Index(sp.Tabs, tab)+1) + "/" + strconv.Itoa(n)
		}
		room := max(w-2-m.method.StringWidth(where), min(w-2, 8))
		c.line(h.X, h.Y, w, span{" ", uv.Style{}}, dot(m.client.AgentStatus(sp.ID)),
			span{m.method.Truncate(text, max(room, 0), "…"), uv.Style{Attrs: uv.AttrBold}}, span{where, look.Current().Quiet})
	}
	if h.Height > 1 {
		c.line(h.X, h.Y+1, w, m.agentSummary()...)
	}
	button := Rect{h.X + h.Width - min(switchWidth, h.Width), h.Y, min(switchWidth, h.Width), h.Height}
	for y := range button.Height {
		label := strings.Repeat(" ", button.Width)
		if y == button.Height-1 {
			label = m.switchText()
		}
		c.line(button.X, button.Y+y, button.Width, span{label, look.Current().ButtonAccent})
	}
}

// agentSummary counts the agents by status, the most urgent first.
func (m *Model) agentSummary() []span {
	count := map[string]int{}
	for _, e := range m.agentEntries() {
		count[e.info.AgentStatus]++
	}
	var out []span
	for _, status := range []string{api.AgentBlocked, api.AgentDone, api.AgentWorking, api.AgentIdle} {
		if n := count[status]; n > 0 {
			out = append(out, span{" ", uv.Style{}}, dot(status), span{" " + strconv.Itoa(n) + " " + status, look.Current().Quiet})
		}
	}
	if out == nil {
		return []span{{" no agents", look.Current().Quiet}}
	}
	return out
}
