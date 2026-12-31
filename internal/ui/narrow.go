// The narrow view follows herdr (src/client/shell/mobile.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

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
	// narrowFoot is the most rows the narrow view takes beside the terminal:
	// the button that opens the switcher, or the keys of a mode.
	narrowFoot = 2

	switchLabel = "≡ Switch"
	newLabel    = "↑ Switch" // while there is a newer version
	closeLabel  = "× Close"
	backLabel   = " ‹ Terminal"
	filesLabel  = " ‹ Files"
	// minBranch is the least the name of a branch is cut to on the button
	// before its words get short.
	minBranch = 4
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

// narrowArrange splits a terminal for the narrow view: nothing above the terminal and
// the button below it. With back a row above that leads back; the panes keep their size.
func narrowArrange(width, height int, back bool) layout {
	foot := min(narrowFoot, height)
	l := layout{foot: Rect{0, height - foot, width, foot}, panes: Rect{0, 0, width, height - foot}}
	if back {
		row := min(1, height-foot)
		l.foot = Rect{0, height - foot - row, width, foot + row}
	}
	return l
}

// clearFoot ends a tab without a terminal above the row that leads back, which only that has.
func (l *layout) clearFoot() {
	for i := range l.groups {
		if g := &l.groups[i]; l.foot.Height > 0 && g.tab != nil && g.tab.Terminal() == "" {
			g.at.Height = min(g.at.Height, l.foot.Y-g.at.Y)
		}
	}
}

// leadsBack reports that the narrow view has a way back from what shows, see leaveTab.
func (m *Model) leadsBack() bool {
	return m.areaHasKeys() && (!m.inFiles() && m.terminal() != "" || m.backToFiles())
}

// buttonRect is where the large button is, the lowest rows of foot.
func buttonRect(foot Rect) Rect {
	h := min(narrowFoot, foot.Height)
	return Rect{foot.X, foot.Y + foot.Height - h, foot.Width, h}
}

// followNarrow keeps what the wide view shows in the tab row or a badge usable
// after the terminal got narrow.
func (m *Model) followNarrow() {
	if !m.narrow() {
		return
	}
	if m.mode.kind != noMode {
		m.full = false // the buttons of the mode are below the terminal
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
	before := m.tabName(m.client.Client, sp, t)
	m.pop = &dialog{
		title: "Rename tab", input: input, buttons: []string{"Save", "Cancel"},
		lost: func(m *Model) bool { _, t := m.tab(id); return t == nil },
		accept: func(m *Model) {
			sp, t := m.tab(id)
			if name := strings.TrimSpace(input.String()); t != nil && name != before && m.renamesTab(sp, t, name) {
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

// footButton is something to tap below the terminal.
type footButton struct {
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
	navigateOn: {
		{}, // the previewed space is named there
		{{" ↑ ", "up"}, {" ↓ ", "down"}, {" ⏎ ", "enter"}, {" list ", actSpaceList}, {" × ", "esc"}},
	},
	resizeModeOn: {
		{{" ← ", "left"}, {" ↓ ", "down"}, {" ↑ ", "up"}, {" → ", "right"}},
		{{" done ", "esc"}},
	},
}

// footButtons are those of the rows below the terminal in l. They lie over all
// of them, so that no tap there reaches a pane.
func (m *Model) footButtons(l layout) []footButton {
	f := l.foot
	switch {
	case f.Height == 0:
		return nil
	case m.areaHasKeys() && m.mode.kind == noMode:
		b := buttonRect(f)
		out := []footButton{{"switch", "", b, target{kind: onSwitch}}}
		if b.Y > f.Y {
			label := backLabel
			if m.backToFiles() {
				label = filesLabel
			}
			out = append(out, footButton{"back", label, Rect{f.X, f.Y, f.Width, b.Y - f.Y}, target{kind: onBack}})
		}
		return out
	case m.mode.kind != noMode:
		return m.modeFoot(f)
	}
	return []footButton{{"switch", "", f, target{kind: onSwitch}}}
}

func (m *Model) modeFoot(f Rect) []footButton {
	out := []footButton{{"foot", "", f, target{kind: onModeKey}}} // the gaps between the keys
	for row, keys := range modeButtons[m.mode.kind] {
		if row >= f.Height || row == 0 && m.mode.search != nil {
			continue
		}
		x := f.X
		for _, k := range keys {
			w := min(m.method.StringWidth(k.label), f.X+f.Width-x)
			if w < 3 {
				break
			}
			out = append(out, footButton{"mode:" + k.key, k.label, Rect{x, f.Y + row, w, 1}, target{kind: onModeKey, action: k.key}})
			x += w + 1
		}
	}
	return out
}

func (m *Model) placeFoot(l layout, add func(Surface, target)) {
	for _, b := range m.footButtons(l) {
		add(Surface{ID: b.id, Rect: b.at}, b.target)
	}
}

// footGesture handles what is tapped below the terminal.
func (m *Model) footGesture(t target, g Gesture) {
	if t.action == actField {
		m.searchGesture(g)
		return
	}
	if !clicked(g) {
		return
	}
	m.client.Ordered(func() {
		switch t.kind {
		case onSwitch:
			m.openSwitcher()
		case onBack:
			m.leaveTab()
		case onModeKey:
			m.modeTap(t.action)
		}
	})
}

// forwardMouse hands an event of the mouse to the program of a pane. Nothing
// below the terminal reaches it: a button still held there is let go where the
// pointer last was on the pane.
func (m *Model) forwardMouse(t tile, g Gesture) {
	ev, x, y := g.Event, g.LX, g.LY
	if f := m.layout().foot; f.Height > 0 && g.Y >= f.Y {
		if ev.Kind != Release {
			return
		}
		x, y, ev.Offset = m.drag.x, m.drag.y, api.MouseOffset{}
	}
	m.drag.x, m.drag.y = x, y
	m.sendMouse(t, ev, x, y)
}

// modeTap is a key of copy or resize mode that was tapped.
func (m *Model) modeTap(key string) {
	switch {
	case m.mode.kind == noMode || key == "":
	case key == actSpaceList:
		m.pickSpace()
	case key == "q" || key == "esc":
		m.leaveMode()
	default:
		m.mode.search = nil
		m.modeKey(tea.Key{}, key)
		m.relayout()
	}
}

func (m *Model) drawFoot(c *canvas, l layout) {
	f := l.foot
	if f.Height == 0 {
		return
	}
	for y := range f.Height {
		c.text(f.X, f.Y+y, f.Width, strings.Repeat(" ", f.Width), uv.Style{})
	}
	switch {
	case m.areaHasKeys() && m.mode.kind == noMode:
		m.drawButton(c, buttonRect(f), m.switchText())
	case m.mode.kind != noMode:
		m.drawModeNote(c, f)
	default:
		m.drawButton(c, f, m.switchText())
	}
	for _, b := range m.footButtons(l) {
		if b.label != "" {
			c.line(b.at.X, b.at.Y, b.at.Width, span{m.pad(b.label, b.at.Width), look.Current().Button})
		}
	}
}

func (m *Model) drawModeNote(c *canvas, f Rect) {
	switch {
	case m.mode.kind == navigateOn:
		c.line(f.X, f.Y, f.Width, span{" NAVIGATE " + m.previewName(), look.Current().Mode})
	case m.mode.search != nil:
		c.line(f.X, f.Y, f.Width, span{" " + m.mode.sign(), look.Current().Mode})
	case f.Height > 1:
		text := strings.TrimSpace(m.mode.counter())
		if m.mode.missed {
			text = "not found"
		}
		if w := m.method.StringWidth(text); w > 0 {
			c.line(f.X+f.Width-w, f.Y+1, w, span{text, look.Current().Mode})
		}
	}
}

// drawButton fills r with the button: label, space and tab in the first row,
// what is being copied, the agents and git in the second.
func (m *Model) drawButton(c *canvas, r Rect, label string) {
	stand := ""
	for _, label := range []string{m.transfers.label, m.cloneLabel()} {
		if label != "" {
			stand += " " + label + " ·"
		}
	}
	stand += m.standText(r.Width - m.method.StringWidth(stand))
	lines := [narrowFoot]string{" " + label + "   " + m.whereText(), stand}
	for y := range min(r.Height, len(lines)) {
		text := m.pad(m.method.Truncate(lines[y], r.Width, "…"), r.Width)
		c.line(r.X, r.Y+y, r.Width, span{text, look.Current().ButtonAccent})
	}
	m.markIcons(c, r, look.IconNames()...)
}

// whereText names the space, its worktree and the tab or view, or the tab of the Files window.
func (m *Model) whereText() string {
	if a := m.files.front(); m.inFiles() && a != nil {
		return look.Labeled(m.iconStyles(), allFilesTitle) + " · " + m.filesName(a)
	}
	sp, tab := m.client.Tab()
	if tab == nil {
		return ""
	}
	text := clean(sp.Name, false)
	for _, g := range sp.Groups {
		if g.ID == tab.Group {
			text += " · " + clean(g.Name, false)
		}
	}
	if k := m.viewWithKeys(); k != "" {
		return text + " · " + look.Labeled(m.iconStyles(), kindTitle(k))
	}
	return text + " · " + m.tabIcon(tab) + m.tabLabel(sp, tab)
}

// standText counts the agents that wait and work and says how git stands. The
// name of the branch is cut first, then the words get short; the number of
// changes stays.
func (m *Model) standText(width int) string {
	count := map[string]int{}
	for _, e := range m.agentEntries() {
		if e.view.ID == m.machine.now.ID {
			count[e.info.AgentStatus]++
		}
	}
	waiting, working := strconv.Itoa(count[api.AgentBlocked]), strconv.Itoa(count[api.AgentWorking])
	text := " " + waiting + " waiting · " + working + " working"
	head, files := m.gitHead()
	if head == "" {
		return text
	}
	changes := ""
	if files > 0 {
		changes = " " + strconv.Itoa(files)
	}
	room := width - m.method.StringWidth(text+" · "+changes)
	if room < min(minBranch, m.method.StringWidth(head)) {
		text = " " + waiting + " wait · " + working + " work"
		room = width - m.method.StringWidth(text+" · "+changes)
	}
	return text + " · " + m.method.Truncate(head, max(room, 1), "…") + changes
}

// gitHead is the branch of the folder in view, or the number of repositories in it,
// and the number of changed files. The Files window is about no folder of a space.
func (m *Model) gitHead() (head string, files int) {
	if m.inFiles() {
		return "", 0
	}
	git, sum := m.stand()
	switch {
	case git != nil:
		return clean(git.Branch, false), git.Files
	case sum != nil:
		return strconv.Itoa(sum.Repos) + " repos", sum.Files
	}
	return "", 0
}
