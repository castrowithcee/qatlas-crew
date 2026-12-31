package ui

import "github.com/castrowithcee/qatlas-crew/internal/config"

// narrowAction is an action in a menu of the narrow view.
type narrowAction struct{ action, label string }

// narrowLine stands between two groups of a menu.
var narrowLine = narrowAction{}

// narrowMenu is a submenu of the switcher.
type narrowMenu struct {
	name    string
	actions []narrowAction
}

// narrowMenus and narrowDirect, together with the lists of the switcher and the
// frames of the panes, reach every action by tapping. A test fails for an
// action that has no way.
var narrowMenus = []narrowMenu{
	{"Pane", []narrowAction{
		{actSplitRight, "Split right"}, {actSplitLeft, "Split left"}, {actSplitUp, "Split up"},
		{actSplitDown, "Split down"}, {actZoom, "Zoom"}, narrowLine,
		{"copy_mode", "Copy mode"}, {"edit_scrollback", "Output in editor"},
		{"clear_pane", "Clear screen"}, {actPutTerminal, putLabel}, {actSaveSnippet, "Save as snippet"}, narrowLine,
		{"rename_pane", "Rename pane"}, narrowLine, {actClosePane, "Close pane"},
	}},
	{"Group", []narrowAction{
		{"cycle_pane_next", "Next group"}, {"cycle_pane_previous", "Previous group"}, {"last_pane", "Last group"}, narrowLine,
		{"focus_pane_left", "Focus left"}, {"focus_pane_down", "Focus down"},
		{"focus_pane_up", "Focus up"}, {"focus_pane_right", "Focus right"}, narrowLine,
		{"swap_pane_left", "Swap left"}, {"swap_pane_down", "Swap down"},
		{"swap_pane_up", "Swap up"}, {"swap_pane_right", "Swap right"}, narrowLine,
		{"even_panes", "Even out the row"},
	}},
	{"Tab", []narrowAction{
		{actNextTab, "Next tab"}, {actPrevTab, "Previous tab"}, narrowLine, {"rename_tab", "Rename tab"},
		{"move_tab_previous", "Move to front"}, {"move_tab_next", "Move to back"},
		narrowLine, {"close_tab", "Close tab"},
	}},
	{"Space", []narrowAction{
		{"workspace_picker", "Choose a space"}, {"previous_workspace", "Previous space"},
		{"next_workspace", "Next space"}, narrowLine, {"rename_workspace", "Rename space"},
		{"new_worktree", "New worktree..."}, {"open_worktree", "Open worktree..."}, narrowLine,
		{"close_workspace", "Close space"}, {"remove_worktree", "Delete worktree checkout..."},
	}},
}

// narrowDirect are the further lines of the switcher itself.
var narrowDirect = []narrowAction{
	{"goto", "Go to"}, {"snippets", "Snippets"}, {"previous_agent", "Previous agent"}, {"next_agent", "Next agent"},
	{"open_notification_target", "Go to notification"}, {"transfers", "Transfers"}, {actClone, "Clone repository…"}, {"clones", "Clones"}, {"fullscreen", "Full screen"},
	{"help", "Keys"}, {actTour, tourName}, {"reload_config", "Reload config"}, {"doctor", doctorTitle}, {"leftovers", leftoversTitle}, {trashAct, trashTitle}, {"update", ""}, {actSession, sessionTitle}, {actDetach, "Detach"},
}

// offersNamed is offers for the name of an action.
func (m *Model) offersNamed(action string) bool { return m.offers(&config.Action{Name: action}) }

func (m *Model) openSubmenu(menu narrowMenu) {
	var entries []entry
	if menu.name == "Pane" && !m.inFiles() {
		entries = m.promptEntries(m.client.Focused())
	}
	for _, a := range menu.actions {
		if a == narrowLine {
			entries = append(entries, sep)
			continue
		}
		if a.action == actPutTerminal && !m.canPut(m.client.Focused()) || !m.offersNamed(a.action) {
			continue
		}
		entries = append(entries, entry{label: a.label, run: func(m *Model) { m.do(a.action) },
			key: m.boundKey(a.action, 0), as: actionHelp(a.action)})
	}
	m.openMenu(0, 0, nil, entries)
}

// openCommands lists the own commands.
func (m *Model) openCommands() {
	var entries []entry
	for i, c := range m.keymap().Commands {
		keys := m.keymap()
		entries = append(entries, entry{label: clean(commandLabel(c), false), run: func(m *Model) {
			m.perform(config.Target{Action: config.CommandAction, Index: i + 1})
		}, key: keyLabel(keys, c.Key, c.Prefix)})
	}
	m.openMenu(0, 0, nil, entries)
}

// actionHelp is the name of an action in the list of actions, which the table of icons knows.
func actionHelp(action string) string {
	for _, a := range config.Actions {
		if a.Name == action {
			return a.Help
		}
	}
	return ""
}
