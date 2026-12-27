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
	actSplitDown  = "split_horizontal"
	actClosePane  = "close_pane"
	actZoom       = "zoom"
	actNewTab     = "new_tab"
	actNextTab    = "next_tab"
	actPrevTab    = "previous_tab"
	actDetach     = "detach"
	actNewSpace   = "new_workspace"

	actSaveSnippet = "save_snippet"
)

// keepsArea are the actions that are not about the terminals: an open area
// stays as it is.
var keepsArea = map[string]bool{"fullscreen": true, "cycle_area": true, "toggle_area_beside": true,
	"toggle_sidebar": true, actNewSpace: true, "rename_workspace": true, "close_workspace": true,
	"workspace_picker": true, "previous_workspace": true, "next_workspace": true, "switch_workspace": true,
	"reload_config": true, "help": true, "new_worktree": true, "open_worktree": true,
	"remove_worktree": true, "settings": true, "goto": true, "snippets": true, actSaveSnippet: true, "transfers": true, "doctor": true, "update": true, actDetach: true}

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
		"cycle_pane_next": stepPane(1), "cycle_pane_previous": stepPane(-1),
		"last_pane":  (*Model).lastPane,
		actClosePane: (*Model).closePane, actZoom: (*Model).zoom,
		actSplitRight: splitTowards(api.Right), actSplitDown: splitTowards(api.Down),
		"resize_mode": (*Model).startResize, "copy_mode": (*Model).startCopy,
		"even_panes":      (*Model).evenPanes,
		"edit_scrollback": (*Model).editScrollback,
		"clear_pane":      func(m *Model) { m.clearPane(m.client.Focused()) },
		actNewTab:         (*Model).newTab, "close_tab": (*Model).closeTab,
		actNextTab: stepTab(1), actPrevTab: stepTab(-1),
		"move_tab_previous": shiftTab(-1), "move_tab_next": shiftTab(1),
		"rename_tab": (*Model).renameCurrent, "fullscreen": (*Model).toggleFull,
		"cycle_area": (*Model).cycleArea, "toggle_area_beside": (*Model).toggleBeside,
		"toggle_sidebar": (*Model).toggleSide, actNewSpace: (*Model).newSpace,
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
		"doctor":    (*Model).showDoctor,
		"snippets":  func(m *Model) { m.showSnippets(m.client.Focused()) },

		actSaveSnippet: func(m *Model) { m.saveSelection(m.client.Focused()) },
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

// perform is do for what a key does, which may carry a number.
func (m *Model) perform(t config.Target) {
	if m.away() && !offline[t.Action] {
		return
	}
	m.client.Ordered(func() {
		if _, tab := m.client.Tab(); tab != nil && t.Action == config.CommandAction {
			m.runCommand(t.Index)
		} else if tab != nil || t.Action == actDetach || m.away() {
			if !keepsArea[t.Action] {
				m.toTerminal()
			}
			if fn := indexed[t.Action]; fn != nil {
				fn(m, t.Index)
			} else if fn := actions[t.Action]; fn != nil {
				fn(m)
			}
		}
	})
}

func focusTowards(direction string) func(*Model) {
	return func(m *Model) {
		m.client.Act(api.MethodPaneFocusDirection, api.PaneDirection{Pane: m.client.Focused(), Direction: direction})
	}
}

func swapTowards(direction string) func(*Model) {
	return func(m *Model) {
		m.client.Act(api.MethodPaneSwap, api.PaneSwap{Pane: m.client.Focused(), Direction: direction})
	}
}

func splitTowards(direction string) func(*Model) {
	return func(m *Model) {
		m.client.Act(api.MethodPaneSplit, api.PaneSplit{Pane: m.client.Focused(), Direction: direction, Focus: true})
	}
}

func (m *Model) focusPane(id state.ID) {
	if id != m.client.Focused() && m.prompt == nil { // the window of a prompt keeps the keyboard
		m.client.Act(api.MethodPaneFocus, api.Target{ID: id})
	}
}

func stepPane(by int) func(*Model) {
	return func(m *Model) {
		_, tab := m.client.Tab()
		ids := tab.PaneIDs()
		m.focusPane(ids[(slices.Index(ids, m.client.Focused())+by+len(ids))%len(ids)])
	}
}

func (m *Model) lastPane() { m.client.Act(api.MethodPaneFocusLast, nil) }

func (m *Model) zoom() {
	if _, tab := m.client.Tab(); len(tab.PaneIDs()) > 1 {
		m.client.Act(api.MethodPaneZoom, api.Target{ID: m.client.Focused()})
	}
}

func (m *Model) evenPanes() {
	if _, tab := m.client.Tab(); len(tab.PaneIDs()) > 1 {
		m.client.Act(api.MethodPaneEven, api.PaneEven{Pane: m.client.Focused()})
	}
}

func (m *Model) clearPane(id state.ID) {
	m.client.Act(api.MethodPaneClear, api.Target{ID: id})
}

func (m *Model) closePane() { m.closePaneID(m.client.Focused()) }

func (m *Model) closeTab() {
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
	if _, tab := m.client.Tab(); tab.ID != id {
		m.client.Act(api.MethodTabSelect, api.Target{ID: id})
	}
}

func (m *Model) switchTab(n int) {
	if sp, _ := m.client.Tab(); sp != nil && n >= 1 && n <= len(sp.Tabs) {
		m.selectTab(sp.Tabs[n-1].ID)
	}
}

// shiftTab moves the shown tab one place.
func shiftTab(by int) func(*Model) {
	return func(m *Model) {
		sp, tab := m.client.Tab()
		to := min(max(slices.Index(sp.Tabs, tab)+by, 0), len(sp.Tabs)-1)
		if to != slices.Index(sp.Tabs, tab) {
			m.client.Act(api.MethodTabMove, api.TabMove{ID: tab.ID, Space: sp.ID, Index: to})
		}
	}
}
