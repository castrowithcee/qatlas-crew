package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Actions that other parts of the frame ask for. config.Actions lists all.
const (
	actSplitRight = "split_vertical"
	actSplitLeft  = "split_left"
	actSplitUp    = "split_up"
	actSplitDown  = "split_horizontal"
	actClosePane  = "close_pane"
	actZoom       = "zoom"
	actNewTab     = "new_tab"
	actNewAgent   = "new_agent"
	actNextTab    = "next_tab"
	actPrevTab    = "previous_tab"
	actDetach     = "detach"
	actNewSpace   = "new_workspace"
	actSession    = "session"
	actClone      = "clone_repository"
	actFullWidth  = "full_width"
	actAllFiles   = "all_files"
	actCloseTab   = "close_tab"
	actTour       = "tour"

	actSaveSnippet = "save_snippet"
	actPutTerminal = "put_in_terminal"
)

// onTerminal are the actions on what a terminal shows. From a tab without one they go to the terminal used last.
var onTerminal = map[string]bool{"copy_mode": true, "edit_scrollback": true, "clear_pane": true, "rename_pane": true,
	actSaveSnippet: true, actPutTerminal: true}

var (
	actions map[string]func(*Model)
	indexed map[string]func(*Model, int) // with a number from 1
)

// Set up here because actions lead back to do, which reads them.
func init() { actions, indexed = makeActions(), makeIndexed() }

func makeActions() map[string]func(*Model) {
	return map[string]func(*Model){
		"focus_pane_left": focusTowards(api.Left), "focus_pane_down": focusTowards(api.Down),
		"focus_pane_up": focusTowards(api.Up), "focus_pane_right": focusTowards(api.Right),
		"swap_pane_left": swapTowards(api.Left), "swap_pane_down": swapTowards(api.Down),
		"swap_pane_up": swapTowards(api.Up), "swap_pane_right": swapTowards(api.Right),
		"resize_pane_left": resizeTowards(api.Left), "resize_pane_down": resizeTowards(api.Down),
		"resize_pane_up": resizeTowards(api.Up), "resize_pane_right": resizeTowards(api.Right),
		"cycle_pane_next": stepGroup(1), "cycle_pane_previous": stepGroup(-1),
		"last_pane":  (*Model).lastPane,
		actClosePane: (*Model).closePane, actZoom: (*Model).zoom,
		actSplitRight: splitTowards(api.Right), actSplitDown: splitTowards(api.Down),
		actSplitLeft: splitTowards(api.Left), actSplitUp: splitTowards(api.Up),
		"resize_mode": (*Model).startResize, "copy_mode": (*Model).startCopy,
		"even_panes":      (*Model).evenGroups,
		"edit_scrollback": (*Model).editScrollback,
		"clear_pane":      func(m *Model) { m.clearPane(m.client.Focused()) },
		actNewAgent:       (*Model).newAgent,
		actNewTab:         (*Model).newTab, actCloseTab: (*Model).closeTab,
		actNextTab: stepTab(1), actPrevTab: stepTab(-1),
		"move_tab_previous": shiftTab(-1), "move_tab_next": shiftTab(1),
		"rename_tab": (*Model).renameCurrent, "fullscreen": (*Model).toggleFull,
		actFullWidth: (*Model).toggleFullWidth, "cycle_area": (*Model).cycleArea,
		"toggle_second_sidebar": (*Model).toggleDock,
		"toggle_sidebar":        (*Model).toggleSide, actNewSpace: (*Model).newSpace,
		"workspace_picker": (*Model).startNavigate, "previous_workspace": stepSpace(-1), "next_workspace": stepSpace(1),
		"previous_agent": stepAgent(-1), "next_agent": stepAgent(1),
		"open_notification_target": (*Model).openToast,
		"rename_workspace":         func(m *Model) { sp, _ := m.client.Tab(); m.renameSpace(sp.ID) },
		"close_workspace":          func(m *Model) { sp, _ := m.client.Tab(); m.askCloseSpace(sp.ID) },
		"new_worktree":             newWorktreeAction, "open_worktree": openWorktreeAction,
		"remove_worktree": removeWorktreeAction,
		"rename_pane":     func(m *Model) { m.renamePane(m.client.Focused()) },
		"reload_config":   (*Model).reloadConfig, "help": (*Model).showKeys,
		actDetach:   (*Model).detach,
		"update":    (*Model).update,
		"settings":  (*Model).openSettings,
		"goto":      (*Model).showGoTo,
		"transfers": (*Model).showTransfers,
		actClone:    (*Model).cloneRepository, "clones": (*Model).showClones,
		"doctor":    (*Model).showDoctor,
		"leftovers": (*Model).showLeftovers,
		trashAct:    (*Model).showTrash,
		actAllFiles: (*Model).toggleFiles,
		actTour:     (*Model).startTour,
		actSession:  (*Model).showSessions,
		"snippets":  func(m *Model) { m.showSnippets(m.terminal()) },

		actSaveSnippet: func(m *Model) { m.saveSelection(m.client.Focused()) },
		actPutTerminal: func(m *Model) { m.putInTerminal(m.client.Focused()) },
	}
}

func makeIndexed() map[string]func(*Model, int) {
	return map[string]func(*Model, int){
		"switch_tab": (*Model).switchTab, "switch_workspace": (*Model).switchSpace,
		"focus_agent": (*Model).switchAgent,
	}
}

// do runs an action once the effect of everything before it is known.
func (m *Model) do(action string) { m.perform(config.Target{Action: action}) }

// withoutTab are the actions for a session without a space.
var withoutTab = map[string]bool{actDetach: true, actClone: true, actAllFiles: true, actTour: true}

// perform is do for what a key does, which may carry a number.
func (m *Model) perform(t config.Target) {
	if m.inFiles() && m.performInFiles(t) {
		return
	}
	if m.away() && !offline[t.Action] {
		return
	}
	m.client.Ordered(func() {
		if _, tab := m.client.Tab(); tab != nil && t.Action == config.CommandAction {
			m.runCommand(t.Index)
		} else if tab != nil || withoutTab[t.Action] || m.away() {
			if onTerminal[t.Action] && m.areaHasKeys() {
				m.inTerminal(actions[t.Action])
			} else if fn := indexed[t.Action]; fn != nil {
				fn(m, t.Index)
			} else if fn := actions[t.Action]; fn != nil {
				fn(m)
			}
		}
	})
}

// inTerminal runs fn once the terminal used last in the space has the keyboard.
func (m *Model) inTerminal(fn func(*Model)) {
	if m.terminal() == "" {
		m.hintRefused("There is no terminal in this space")
		return
	}
	m.toTerminal()
	m.client.Ordered(func() {
		if m.client.Focused() != "" {
			fn(m)
		}
	})
}

// focusKey goes to the tab with the state.Tab.Key and reports whether there is one.
func (m *Model) focusKey(key state.ID) bool {
	for _, sp := range m.client.Spaces() {
		for _, t := range sp.Tabs {
			switch {
			case key == "" || t.Key() != key:
			case t.Kind == state.KindTerminal:
				m.goToPane(key)
				return true
			default:
				m.selectTab(key)
				return true
			}
		}
	}
	return false
}

func (m *Model) clearPane(id state.ID) {
	m.client.Act(api.MethodPaneClear, api.Target{ID: id})
}

func (m *Model) closePane() {
	if k := m.viewWithKeys(); k != "" && k != kindPrompt { // which is about the pane
		m.closeTab()
		return
	}
	if _, tab := m.client.Tab(); tab.Kind != state.KindTerminal { // the pane of a mirror is not of this tab
		m.closeTab()
		return
	}
	m.closePaneID(m.client.Focused())
}

// closeTab closes the active tab, or the view that has the keyboard in its place.
func (m *Model) closeTab() {
	if k := m.viewWithKeys(); k != "" {
		m.closeView(k)
		return
	}
	_, tab := m.client.Tab()
	m.closeTabID(tab.ID)
}

func stepTab(by int) func(*Model) {
	return func(m *Model) {
		sp, tab := m.client.Tab()
		n := len(sp.Tabs)
		m.selectTab(sp.Tabs[(slices.Index(sp.Tabs, tab)+by+n)%n].ID)
	}
}

func (m *Model) selectTab(id state.ID) {
	m.closeFiles()
	m.leaveViewFor(tabIn(m.client.Client, id))
	if _, tab := m.client.Tab(); tab == nil || tab.ID != id {
		m.client.Act(api.MethodTabSelect, api.Target{ID: id})
	}
}

func (m *Model) switchTab(n int) {
	if sp, _ := m.client.Tab(); sp != nil && n >= 1 && n <= len(sp.Tabs) {
		m.selectTab(sp.Tabs[n-1].ID)
	}
}

// shiftTab moves the shown tab one place in its group.
func shiftTab(by int) func(*Model) {
	return func(m *Model) {
		sp, tab := m.client.Tab()
		tabs := sp.StackTabs(tab.Stack)
		from := slices.Index(tabs, tab)
		if to := from + by; to >= 0 && to < len(tabs) {
			m.moveTab(tab.ID, to+max(by, 0))
		}
	}
}
