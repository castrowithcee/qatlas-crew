// The menus and their entries follow herdr (src/client/shell/context_menu.rs
// and global_menu.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// asksForMenu reports the gestures that open a context menu.
func asksForMenu(g Gesture) bool {
	return g.Kind == Click && g.Button == Right || g.Kind == LongPress
}

// contextGesture opens the menu of what was clicked, if it has one.
func (m *Model) contextGesture(t target, g Gesture) bool {
	if !asksForMenu(g) || m.prompt != nil || !m.mouseSettings().Capture { // menus are a control of qcrew
		return false
	}
	var open func()
	switch t.kind {
	case onSpace, onGroups:
		open = func() {
			menu := func(m *Model) { m.spaceMenu(t.id, g.X, g.Y) }
			m.onMachine(t.machine, destination{space: t.id}, menu)
		}
	case onHost, onHostFold:
		open = func() { m.hostMenu(t.machine, g.X, g.Y) }
	case onTab, onClose:
		open = func() { m.tabMenu(t.id, g.X, g.Y) }
	case onScreen, onFrame:
		open = func() { m.paneMenu(t.tile.id, g.X, g.Y) }
	case onAgent:
		open = func() {
			menu := func(m *Model) { m.agentMenu(t.id, g.X, g.Y) }
			m.onMachine(t.machine, destination{pane: t.id}, menu)
		}
	case onSpacesTab, onAgentsTab, onListHead:
		if m.pop != nil { // the tabs of the switcher
			return false
		}
		open = func() { m.listsMenu(g.X, g.Y) }
	default:
		return false
	}
	m.client.Ordered(open)
	return true
}

// longPressable are the surfaces that wait for a long press. Everywhere else a
// slow click stays a click.
func longPressable(k targetKind) bool {
	return k == onSpace || k == onHost || k == onHostFold || k == onTab || k == onScreen || k == onFrame || k == onAgent || k == onSwitchItem
}

// waitsLong reports whether a press there may become a long one.
func (m *Model) waitsLong(s Surface, ev Event) bool {
	t := m.targets[s.ID]
	if t.kind == onAreaBody {
		a, ok := m.areas.list[t.area-1].(LongPresser)
		return ok && a.LongPressAt(ev.X-s.Rect.X, ev.Y-s.Rect.Y)
	}
	if t.kind == onSpacesTab || t.kind == onAgentsTab || t.kind == onListHead {
		return m.pop == nil
	}
	return longPressable(t.kind)
}

// longMsg says that a button may have been down long enough.
type longMsg struct{}

func (longMsg) fire(m *Model) {
	for _, g := range m.router.Tick() {
		m.gesture(g)
	}
}

func (m *Model) spaceByID(id state.ID) *state.Space {
	i := slices.IndexFunc(m.client.Spaces(), func(sp *state.Space) bool { return sp.ID == id })
	if i < 0 {
		return nil
	}
	return m.client.Spaces()[i]
}

// paneByID returns the tab that holds a pane and that tab's space.
func (m *Model) paneByID(id state.ID) (*state.Space, *state.Tab) {
	for _, sp := range m.client.Spaces() {
		for _, t := range sp.Tabs {
			if t.Pane(id) != nil {
				return sp, t
			}
		}
	}
	return nil, nil
}

// spaceMenu opens the menu of a space or of a worktree group.
func (m *Model) spaceMenu(id state.ID, x, y int) {
	sp := m.spaceByID(id)
	if sp == nil {
		m.groupMenu(id, x, y)
		return
	}
	closing := "Close"
	if len(sp.Groups) > 0 {
		closing = "Close group"
	}
	entries := append(m.pathEntries(api.PathAt{FilesAt: api.FilesAt{Space: id}}),
		m.pinEntry(sp),
		entry{"Rename", func(m *Model) { m.renameSpace(id) }},
		entry{closing, func(m *Model) { m.askCloseSpace(id) }})
	entries = append(entries, m.worktreeEntries(sp)...)
	if len(sp.Groups) > 0 && !m.flat() && !m.narrow() {
		fold := "Collapse"
		if m.collapsed(sp) {
			fold = "Expand"
		}
		entries = append(entries, entry{fold, func(m *Model) { m.sideClick(target{kind: onGroups, id: id}) }})
	}
	m.openMenu(x, y, func(m *Model) bool { return m.spaceByID(id) == nil }, entries)
}

func (m *Model) tabMenu(id state.ID, x, y int) {
	sp, t := m.tab(id)
	if t == nil {
		return
	}
	space, group, stack := sp.ID, t.Group, t.Stack
	m.openMenu(x, y, func(m *Model) bool { _, t := m.tab(id); return t == nil }, []entry{
		{"New tab", func(m *Model) {
			m.toTerminal()
			m.newTabIn(space, group, stack)
		}},
		{"Rename", func(m *Model) { m.editTabName(id) }},
		m.copyPathEntry(api.PathAt{Pane: t.PaneIDs()[0]}),
		{"Close", func(m *Model) { m.closeTabID(id) }},
	})
}

// editTabName starts to rename a tab, which is edited in its row.
func (m *Model) editTabName(id state.ID) {
	m.toTerminal()
	m.selectTab(id)
	m.client.Ordered(func() { m.startRename(id) })
}

// agentMenu opens the menu of an agent in the list of agents.
func (m *Model) agentMenu(id state.ID, x, y int) {
	_, t := m.paneByID(id)
	if t == nil {
		return
	}
	tab := t.ID
	entries := []entry{{"Go to agent", func(m *Model) {
		m.toTerminal()
		m.focusPane(id)
	}}}
	entries = append(entries, m.pathEntries(api.PathAt{Pane: id})...)
	entries = append(entries, entry{"Rename tab", func(m *Model) { m.editTabName(tab) }})
	m.openMenu(x, y, func(m *Model) bool { _, t := m.paneByID(id); return t == nil }, entries)
}

func (m *Model) paneMenu(id state.ID, x, y int) {
	_, tab := m.paneByID(id)
	if tab == nil {
		return
	}
	entries := append(m.promptEntries(id), m.copyPathEntry(api.PathAt{Pane: id}))
	entries = append(entries, entry{"Rename pane", func(m *Model) { m.renamePane(id) }})
	if tab.Pane(id).Name != "" {
		entries = append(entries, entry{"Clear pane name", func(m *Model) {
			m.client.Act(api.MethodPaneRename, api.Rename{ID: id})
		}})
	}
	if focused := m.client.Focused(); focused != id && tab.Pane(focused) != nil {
		entries = append(entries, entry{"Swap with focused pane", func(m *Model) {
			m.client.Act(api.MethodPaneSwap, api.PaneSwap{Pane: m.client.Focused(), With: id})
		}})
	}
	if tab.Zoomed == "" {
		entries = append(entries, entry{"Move to…", func(m *Model) { m.moveMenu(id, x, y) }})
	}
	entries = append(entries, entry{"Last pane", func(m *Model) { m.do("last_pane") }})
	entries = append(entries, splitEntries(id)...)
	if len(tab.PaneIDs()) > 1 {
		entries = append(entries, entry{"Zoom", func(m *Model) {
			m.client.Act(api.MethodPaneZoom, api.Target{ID: id})
		}})
	}
	entries = append(entries, entry{"Clear screen", func(m *Model) { m.clearPane(id) }})
	entries = append(entries, entry{"Snippets", func(m *Model) { m.showSnippets(id) }})
	pass := "Send right-clicks to pane"
	if m.client.Pane(id).PassRight {
		pass = "Use qcrew right-click menu"
	}
	entries = append(entries,
		entry{pass, func(m *Model) { m.togglePassRight(id) }},
		entry{"Close pane", func(m *Model) { m.closePaneID(id) }})
	m.openMenu(x, y, func(m *Model) bool { _, t := m.paneByID(id); return t == nil }, entries)
}

func splitEntries(id state.ID) []entry {
	split := func(label, direction string) entry {
		return entry{label, func(m *Model) {
			m.toTerminal()
			m.client.Act(api.MethodPaneSplit, api.PaneSplit{Pane: id, Direction: direction, Focus: true})
		}}
	}
	return []entry{split("Split right", api.Right), split("Split down", api.Down)}
}

// splitMenu is the menu of the button that puts a new terminal beside a group.
func (m *Model) splitMenu(stack state.ID, x, y int) {
	split := func(label, direction string) entry {
		return entry{label, func(m *Model) {
			m.toTerminal()
			m.client.Act(api.MethodStackSplit, api.StackSplit{Stack: stack, Direction: direction, Focus: true})
		}}
	}
	m.openMenu(x, y, func(m *Model) bool { return !m.hasStack(stack) }, []entry{split("Split right", api.Right),
		split("Split left", api.Left), split("Split up", api.Up), split("Split down", api.Down)})
}

// togglePassRight lets the program of a pane have the right button, or takes
// it back. With a modifier key or on the frame it opens the menu all the same.
func (m *Model) togglePassRight(id state.ID) {
	to := api.RightClickPane
	if m.client.Pane(id).PassRight {
		to = api.RightClickMenu
	}
	m.client.Send(api.MethodPaneInputSet, api.PaneInputSet{Pane: id, RightClick: to})
}

func (m *Model) globalMenu(x, y int) {
	var entries []entry
	newer := m.side.newVersion() != ""
	if newer {
		entries = m.updateEntries() // first, because it waits
	}
	entries = append(entries, m.promptEntries(m.client.Focused())...)
	entries = append(entries,
		entry{"Settings", (*Model).openSettings},
		entry{"Actions", (*Model).showActions},
		entry{"Keys", (*Model).showKeys},
		entry{"Go to", (*Model).showGoTo},
		entry{"Snippets", func(m *Model) { m.showSnippets(m.client.Focused()) }},
		entry{"Reload config", (*Model).reloadConfig},
		entry{doctorTitle, (*Model).showDoctor},
	)
	if !newer {
		entries = append(entries, m.updateEntries()...)
	}
	m.openMenu(x, y, nil, append(entries, entry{"Detach", (*Model).detach}))
}
