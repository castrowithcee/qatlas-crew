package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// prefixKey opens the keys of prefixKeys. Pressed twice it goes to the program.
const prefixKey = "ctrl+b"

// Names of actions. The number of a tab is in the name of its action.
const (
	actFocusLeft   = "focus_pane_left"
	actFocusDown   = "focus_pane_down"
	actFocusUp     = "focus_pane_up"
	actFocusRight  = "focus_pane_right"
	actFocusNext   = "cycle_pane_next"
	actSwapLeft    = "swap_pane_left"
	actSwapDown    = "swap_pane_down"
	actSwapUp      = "swap_pane_up"
	actSwapRight   = "swap_pane_right"
	actSplitRight  = "split_vertical"
	actSplitDown   = "split_horizontal"
	actClosePane   = "close_pane"
	actZoom        = "zoom"
	actNewTab      = "new_tab"
	actNextTab     = "next_tab"
	actPrevTab     = "previous_tab"
	actCloseTab    = "close_tab"
	actDetach      = "detach"
	actTab         = "switch_tab_"
	actRenameTab   = "rename_tab"
	actFullscreen  = "fullscreen"
	actArea        = "cycle_area"
	actBeside      = "toggle_area_beside"
	actSidebar     = "toggle_sidebar"
	actNewSpace    = "new_workspace"
	actRenameSpace = "rename_workspace"
	actCloseSpace  = "close_workspace"
	actRenamePane  = "rename_pane"
	actReload      = "reload_config"
	actHelp        = "help"
)

// keepsArea are the actions that are not about the terminals: an open area
// stays as it is.
var keepsArea = map[string]bool{actFullscreen: true, actArea: true, actBeside: true, actSidebar: true, actNewSpace: true,
	actRenameSpace: true, actCloseSpace: true, actReload: true, actHelp: true, actDetach: true}

// prefixKeys maps the keys after the prefix to actions, as herdr does.
var prefixKeys = map[string]string{
	"h": actFocusLeft, "j": actFocusDown, "k": actFocusUp, "l": actFocusRight,
	"left": actFocusLeft, "down": actFocusDown, "up": actFocusUp, "right": actFocusRight,
	"shift+h": actSwapLeft, "shift+j": actSwapDown, "shift+k": actSwapUp, "shift+l": actSwapRight,
	"tab": actFocusNext, "v": actSplitRight, "-": actSplitDown, "x": actClosePane, "z": actZoom,
	"f": actFullscreen, "a": actArea, "d": actBeside, "shift+t": actRenameTab,
	"b": actSidebar, "shift+n": actNewSpace,
	"shift+w": actRenameSpace, "shift+d": actCloseSpace, "shift+p": actRenamePane,
	"shift+r": actReload, "?": actHelp,
	"c": actNewTab, "n": actNextTab, "p": actPrevTab, "shift+x": actCloseTab, "q": actDetach,
	"1": actTab + "1", "2": actTab + "2", "3": actTab + "3", "4": actTab + "4", "5": actTab + "5",
	"6": actTab + "6", "7": actTab + "7", "8": actTab + "8", "9": actTab + "9",
}

var actions map[string]func(*Model)

// Set up here because actions lead back to do, which reads them.
func init() { actions = makeActions() }

func makeActions() map[string]func(*Model) {
	out := map[string]func(*Model){
		actFocusLeft: focusTowards(api.Left), actFocusDown: focusTowards(api.Down),
		actFocusUp: focusTowards(api.Up), actFocusRight: focusTowards(api.Right),
		actSwapLeft: swapTowards(api.Left), actSwapDown: swapTowards(api.Down),
		actSwapUp: swapTowards(api.Up), actSwapRight: swapTowards(api.Right),
		actFocusNext: (*Model).focusNext, actClosePane: (*Model).closePane, actZoom: (*Model).zoom,
		actSplitRight: splitTowards(api.Right), actSplitDown: splitTowards(api.Down),
		actNewTab: (*Model).newTab, actCloseTab: (*Model).closeTab,
		actNextTab: stepTab(1), actPrevTab: stepTab(-1),
		actDetach:    (*Model).detach,
		actRenameTab: (*Model).renameCurrent, actFullscreen: (*Model).toggleFull,
		actArea: (*Model).cycleArea, actBeside: (*Model).toggleBeside,
		actSidebar: (*Model).toggleSide, actNewSpace: (*Model).newSpace,
		actRenameSpace: func(m *Model) { sp, _ := m.client.Tab(); m.renameSpace(sp.ID) },
		actCloseSpace:  func(m *Model) { sp, _ := m.client.Tab(); m.askCloseSpace(sp.ID) },
		actRenamePane:  func(m *Model) { m.renamePane(m.client.Focused()) },
		actReload:      (*Model).reloadConfig, actHelp: (*Model).showKeys,
	}
	for i := range 9 {
		out[actTab+string(rune('1'+i))] = func(m *Model) {
			if sp, _ := m.client.Tab(); sp != nil && i < len(sp.Tabs) {
				m.selectTab(sp.Tabs[i].ID)
			}
		}
	}
	return out
}

// do runs an action once the effect of everything before it is known.
func (m *Model) do(action string) {
	m.client.Ordered(func() {
		if _, tab := m.client.Tab(); tab != nil || action == actDetach {
			if !keepsArea[action] {
				m.toTerminal()
			}
			actions[action](m)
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
	if id != m.client.Focused() {
		m.client.Act(api.MethodPaneFocus, api.Target{ID: id})
	}
}

func (m *Model) focusNext() {
	_, tab := m.client.Tab()
	ids := tab.PaneIDs()
	m.focusPane(ids[(slices.Index(ids, m.client.Focused())+1)%len(ids)])
}

func (m *Model) zoom() {
	if _, tab := m.client.Tab(); len(tab.PaneIDs()) > 1 {
		m.client.Act(api.MethodPaneZoom, api.Target{ID: m.client.Focused()})
	}
}

func (m *Model) closePane() { m.closePaneID(m.client.Focused()) }

func (m *Model) closeTab() {
	_, tab := m.client.Tab()
	m.closeTabID(tab.ID)
}

func (m *Model) newTab() {
	sp, _ := m.client.Tab()
	m.client.Act(api.MethodTabCreate, api.TabCreate{Space: sp.ID, Focus: true})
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
