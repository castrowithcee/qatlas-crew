// Navigate mode follows herdr (src/client/shell/input.rs and
// workspace_navigation.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// startNavigate opens the mode in which spaces and panes are reached without
// the prefix. Its preview starts on the shown space.
func (m *Model) startNavigate() {
	m.leaveMode()
	m.showList(false)
	m.mode = keyMode{kind: navigateOn, pane: m.client.Focused(), preview: m.foldID(m.currentEntry())}
	m.relayout()
}

// markedEntry is the space or group that is shaded in the list: the preview
// while navigating, else the shown one.
func (m *Model) markedEntry() state.ID {
	if m.mode.kind == navigateOn {
		return m.mode.preview
	}
	return m.foldID(m.currentEntry())
}

// previewName is the name of the space or group the preview is on.
func (m *Model) previewName() string {
	for _, e := range m.spaceEntries() {
		switch {
		case e.key() != m.mode.preview:
		case e.group != nil:
			return clean(e.group.Name, false)
		default:
			return clean(e.space.Name, false)
		}
	}
	return ""
}

// movePreview goes round the list, and in the narrow view stops at its ends.
func (m *Model) movePreview(by int) {
	entries := m.spaceEntries()
	n := len(entries)
	if n == 0 {
		return
	}
	i := slices.IndexFunc(entries, func(e sideEntry) bool { return e.key() == m.mode.preview })
	switch {
	case i < 0 && by < 0:
		i = n - 1
	case i < 0:
		i = 0
	case m.narrow():
		i = min(max(i+by, 0), n-1)
	default:
		i = (i + by + n) % n
	}
	m.mode.preview = entries[i].key()
	if on := entries[i].view.ID; m.hostFolded(on) { // it opens for the preview, as in herdr
		m.foldHost(on)
	}
	m.relayout()
}

// openNavigated leaves the mode for a space or group.
func (m *Model) openNavigated(key state.ID) {
	m.leaveMode()
	machine, id := splitKey(key)
	m.client.Ordered(func() { m.openSpace(machine, id) })
}

// navigateKey takes a key of navigate mode. None of them reaches the program.
// The keys of the preview come first, as in herdr.
func (m *Model) navigateKey(k tea.Key, name string) {
	if name == "esc" {
		m.leaveMode()
		return
	}
	bound, _ := m.keymap().InNavigate(name)
	if m.revealPreview(k, name) {
		return
	}
	switch {
	case bound.Action == "navigate_workspace_up":
		m.movePreview(-1)
	case bound.Action == "navigate_workspace_down":
		m.movePreview(1)
	case name == "enter" || k.Code == tea.KeyKpEnter && k.Mod == 0:
		m.openNavigated(m.mode.preview)
	case len(name) == 1 && name >= "1" && name <= "9":
		m.openNumbered(int(name[0] - '0'))
	case name == "space" && bound.Action == "" && m.foldsMarked():
	case !m.navigatePane(name, bound.Action):
		m.navigatePrefixed(name)
	}
}

// revealPreview scrolls the list of spaces back to the previewed one for a key that acts on it, and reports whether it
// was out of view.
func (m *Model) revealPreview(k tea.Key, name string) bool {
	side := m.layout().side
	if name != "enter" && name != "space" && k.Code != tea.KeyKpEnter || side.Width == 0 || m.narrow() {
		return false
	}
	spaces, list := m.spaceList(m.side.parts(side))
	i := slices.IndexFunc(spaces, func(e sideEntry) bool { return m.marks(e, m.mode.preview) })
	if i < 0 || list.body.Height == 0 || !outOfView(i, list.first, list.end()-list.first) {
		return false
	}
	m.side.seenSpace = sideSeen{}
	m.relayout()
	return true
}

// openNumbered opens the space or group in that row of the list, if there is one.
func (m *Model) openNumbered(n int) {
	if entries := m.spaceEntries(); n <= len(entries) {
		m.openNavigated(entries[n-1].key())
	}
}

// navigatePane takes the keys that focus a pane and reports whether name is one.
// Tab leaves the mode, the keys of a direction stay in it.
func (m *Model) navigatePane(name, bound string) bool {
	switch {
	case name == "tab":
		m.leaveMode()
		m.do("cycle_pane_next")
	case name == "shift+tab":
		m.leaveMode()
		m.do("cycle_pane_previous")
	case name == "left":
		m.do("focus_pane_left")
	case name == "right":
		m.do("focus_pane_right")
	case bound != "":
		m.do("focus" + strings.TrimPrefix(bound, "navigate"))
	default:
		return false
	}
	return true
}

// navigatePrefixed runs what a key does after the prefix, which leaves the
// mode. The keys that focus a pane are those of the mode alone.
func (m *Model) navigatePrefixed(name string) {
	t, ok := m.keymap().Prefixed(name)
	switch {
	case !ok && name == "ctrl+[":
		m.leaveMode()
	case !ok || strings.HasPrefix(t.Action, "focus_pane_") || !m.targetExists(t):
	case t.Action == "workspace_picker":
		m.leaveMode()
	default:
		m.leaveMode()
		m.perform(t)
	}
}

// targetExists reports that there is what a key with a number goes to.
func (m *Model) targetExists(t config.Target) bool {
	switch t.Action {
	case "switch_tab":
		sp, _ := m.client.Tab()
		return sp != nil && t.Index <= len(sp.Tabs)
	case "switch_workspace":
		return t.Index <= len(m.allSpaces())
	case "focus_agent":
		return t.Index <= len(m.agentEntries())
	}
	return true
}
