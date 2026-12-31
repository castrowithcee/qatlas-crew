// The menus and their entries follow herdr (src/client/shell/context_menu.rs
// and global_menu.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"cmp"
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
	if !asksForMenu(g) || !m.mouseSettings().Capture { // menus are a control of qcrew
		return false
	}
	var open func()
	switch t.kind {
	case onSpace, onGroups:
		open = func() {
			menu := func(m *Model) { m.spaceMenu(t.id, g.X, g.Y) }
			m.onMachine(t.machine, destination{space: t.id}, menu)
		}
	case onHost:
		open = func() { m.hostMenu(t.machine, g.X, g.Y) }
	case onTab, onClose:
		open = func() { m.tabMenu(t.id, g.X, g.Y) }
	case onNewTab:
		open = func() { m.newTabMenu(cmp.Or(t.stack, m.client.Stack()), g.X, g.Y) }
	case onView:
		open = func() { m.viewMenu(state.Kind(t.action), g.X, g.Y) }
	case onScreen, onFrame:
		open = func() { m.paneMenu(t.tile.id, g.X, g.Y) }
		if t.kind == onScreen && t.tile.screen != nil {
			at, was := cell(t.tile, g.LX, g.LY), still(t.tile.screen)
			open = func() { m.screenMenu(was, at, g.X, g.Y) }
		}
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
	return k == onSpace || k == onHost || k == onTab || k == onView || k == onNewTab || k == onScreen || k == onFrame || k == onAgent || k == onSwitchItem
}

// waitsLong reports whether a press there may become a long one.
func (m *Model) waitsLong(s Surface, ev Event) bool {
	t := m.targets[s.ID]
	if t.kind == onAreaBody {
		of := m.areaAt(t)
		if of == nil {
			return false
		}
		a, ok := of.Area.(LongPresser)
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
	return findPane(m.client.Client, id)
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
		entry{label: "Rename", run: func(m *Model) { m.renameSpace(id) }, key: m.boundKey("rename_workspace", 0)},
		sep)
	if m.goesBeside(m.machine.now.ID, sp) {
		entries = append(entries, besideEntry(id))
	}
	entries = append(append(entries, m.newAgentEntry(agentPlace{space: id})), m.worktreeEntries(sp)...)
	if len(sp.Groups) > 0 && !m.flat() && !m.narrow() {
		fold := "Collapse"
		if m.collapsed(sp) {
			fold = "Expand"
		}
		entries = append(entries, entry{label: fold, run: func(m *Model) { m.sideClick(target{kind: onGroups, id: id}) }})
	}
	entries = append(entries, sep, entry{label: closing, run: func(m *Model) { m.askCloseSpace(id) },
		key: m.boundKey("close_workspace", 0), as: "Close the space"})
	m.openMenu(x, y, func(m *Model) bool { return m.spaceByID(id) == nil }, entries)
}

func (m *Model) tabMenu(id state.ID, x, y int) {
	sp, t := m.tab(id)
	if t == nil {
		return
	}
	space, group, stack := sp.ID, t.Group, t.Stack
	entries := []entry{
		{label: "New tab", run: func(m *Model) {
			m.newTabIn(space, group, stack)
		}, key: m.boundKey("new_tab", 0)},
		sep,
	}
	if of := t.Of; of != "" { // it is called after a space
		entries = append(entries, entry{label: "Go to agent", run: func(m *Model) { m.goToPane(of) }})
	} else {
		entries = append(entries,
			entry{label: "Rename", run: func(m *Model) { m.editTabName(id) }, key: m.boundKey("rename_tab", 0)})
	}
	entries = append(entries, m.copyPathEntry(pathOfTab(t)), sep)
	if len(sp.StackTabs(stack)) > 1 && !m.narrow() {
		move := func(label, direction string) entry {
			return entry{label: label, run: func(m *Model) { m.moveBeside(id, stack, direction) }}
		}
		entries = append(entries, move("Move right", api.Right), move("Move left", api.Left),
			move("Move up", api.Up), move("Move down", api.Down), sep)
	}
	entries = append(entries,
		entry{label: "Close", run: func(m *Model) { m.closeTabID(id) }, key: m.boundKey("close_tab", 0), as: "Close the tab"})
	m.openMenu(x, y, func(m *Model) bool { _, t := m.tab(id); return t == nil }, entries)
}

// pathOfTab is the folder of a tab, where its program is or the one it shows, or its file.
func pathOfTab(t *state.Tab) api.PathAt {
	if pane := t.Terminal(); pane != "" {
		return api.PathAt{Pane: pane}
	}
	return api.PathAt{FilesAt: api.FilesAt{Space: t.ID, Path: t.Path}}
}

// editTabName starts to rename a tab, which is edited in its row.
func (m *Model) editTabName(id state.ID) {
	m.selectTab(id)
	m.client.Ordered(func() { m.startRename(id) })
}

// agentMenu opens the menu of an agent in the list of agents.
func (m *Model) agentMenu(id state.ID, x, y int) {
	sp, t := m.paneByID(id)
	if t == nil {
		return
	}
	tab := t.ID
	entries := []entry{{label: "Go to agent", run: func(m *Model) { m.goToPane(id) }}}
	if m.goesBeside(m.machine.now.ID, sp) {
		entries = append(entries, besideEntry(id))
	}
	entries = append(entries, m.pathEntries(api.PathAt{Pane: id})...)
	entries = append(entries, entry{label: "Rename tab", run: func(m *Model) { m.editTabName(tab) }, key: m.boundKey("rename_tab", 0)})
	m.openMenu(x, y, func(m *Model) bool { _, t := m.paneByID(id); return t == nil }, entries)
}

// paneMenu opens the menu of a pane, below what is said about the place in it.
func (m *Model) paneMenu(id state.ID, x, y int, place ...entry) {
	sp := m.space()
	if sp == nil || sp.ShowingPane(id) == nil {
		return
	}
	tab := sp.ShowingPane(id)
	folder := m.copyPathEntry(api.PathAt{Pane: id})
	if len(place) > 0 { // which has the path there
		folder.label, folder.as = "Copy folder path", folder.label
	}
	entries := slices.Concat(place, m.promptEntries(id), []entry{folder}, m.putEntries(id))
	entries = append(entries,
		entry{label: "Save as snippet", run: func(m *Model) { m.saveSelection(id) }, key: m.boundKey(actSaveSnippet, 0)},
		entry{label: "Snippets", run: func(m *Model) { m.showSnippets(id) }, key: m.boundKey("snippets", 0)},
		sep,
		entry{label: "Rename pane", run: func(m *Model) { m.renamePane(id) }, key: m.boundKey("rename_pane", 0)})
	if m.paneOf(tab).Name != "" {
		entries = append(entries, entry{label: "Clear pane name", run: func(m *Model) {
			m.client.Act(api.MethodPaneRename, api.Rename{ID: id})
		}})
	}
	entries = append(entries, sep)
	entries = append(entries, m.splitEntries(tab.Stack)...)
	entries = append(entries, sep)
	entries = append(entries, m.arrangeEntries(sp, id, tab, x, y)...)
	closes := func(m *Model) { m.closePaneID(id) }
	if tab.Kind == state.KindMirror {
		closes = func(m *Model) { m.closeTabID(tab.ID) }
	}
	pass := "Send right-clicks to pane"
	if m.client.Pane(id).PassRight {
		pass = "Use qcrew right-click menu"
	}
	entries = append(entries, sep,
		entry{label: "Clear screen", run: func(m *Model) { m.clearPane(id) }, key: m.boundKey("clear_pane", 0)},
		entry{label: pass, run: func(m *Model) { m.togglePassRight(id) }},
		sep,
		entry{label: "Close pane", run: closes, key: m.boundKey(actClosePane, 0)})
	m.openMenu(x, y, func(m *Model) bool { _, t := m.tab(tab.ID); return t == nil }, entries)
}

// arrangeEntries are those of a pane menu that change which group shows and has the keyboard, and where the pane is.
func (m *Model) arrangeEntries(sp *state.Space, id state.ID, tab *state.Tab, x, y int) []entry {
	var entries []entry
	if len(sp.Stacks()) > 1 && !m.narrow() {
		stack := tab.Stack
		entries = append(entries, entry{label: "Zoom", run: func(m *Model) {
			m.focusStack(stack)
			m.client.Ordered(m.zoom)
		}, key: m.boundKey(actZoom, 0)})
	}
	if tab.Kind != state.KindMirror { // the pane stays in its space
		entries = append(entries, entry{label: "Move to…", run: func(m *Model) { m.moveMenu(id, x, y) }})
	}
	return append(entries,
		entry{label: "Last group", run: func(m *Model) { m.do("last_pane") }, key: m.boundKey("last_pane", 0)})
}

// splitEntries put a new terminal beside a group, in the menu of its button and in that of a terminal.
func (m *Model) splitEntries(stack state.ID) []entry {
	split := func(label, direction, action string) entry {
		return entry{label: label, run: func(m *Model) {
			m.splitStack(stack, direction)
		}, key: m.boundKey(action, 0)}
	}
	return []entry{split("Split right", api.Right, actSplitRight), split("Split left", api.Left, actSplitLeft),
		split("Split up", api.Up, actSplitUp), split("Split down", api.Down, actSplitDown)}
}

// splitMenu is the menu of the button that puts a new terminal beside a group.
func (m *Model) splitMenu(stack state.ID, x, y int) {
	m.openMenu(x, y, func(m *Model) bool { return !m.hasStack(stack) }, m.splitEntries(stack))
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
		entry{label: "Settings", run: (*Model).openSettings, key: m.boundKey("settings", 0)},
		entry{label: "Actions", run: (*Model).showActions, key: m.actionsKeys()[0]},
		entry{label: "Keys", run: (*Model).showKeys, key: m.boundKey("help", 0), as: "All keys"},
		entry{label: "Go to", run: (*Model).showGoTo, key: m.boundKey("goto", 0), as: "Go to a space or pane"},
		entry{label: "Snippets", run: func(m *Model) { m.showSnippets(m.terminal()) }, key: m.boundKey("snippets", 0)},
		entry{label: "Reload config", run: (*Model).reloadConfig, key: m.boundKey("reload_config", 0),
			as: "Read the settings file again"},
		entry{label: tourName, run: (*Model).startTour, key: m.boundKey(actTour, 0)},
		sep,
		entry{label: doctorTitle, run: (*Model).showDoctor, key: m.boundKey("doctor", 0)},
		entry{label: leftoversTitle, run: (*Model).showLeftovers, key: m.boundKey("leftovers", 0)},
	)
	if !newer {
		entries = append(entries, m.updateEntries()...)
	}
	if m.side.Sessions != nil {
		entries = append(entries, entry{label: sessionTitle, run: (*Model).showSessions, key: m.boundKey(actSession, 0)})
	}
	m.openMenu(x, y, nil, append(entries, entry{label: "Detach", run: (*Model).detach, key: m.boundKey(actDetach, 0),
		as: "Detach, programs go on"}))
}
