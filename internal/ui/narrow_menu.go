package ui

import "github.com/castrowithcee/qatlas-crew/internal/config"

// narrowAction is an action in a menu of the narrow view.
type narrowAction struct{ action, label string }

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
		{actSplitRight, "Split right"}, {actSplitDown, "Split down"}, {actZoom, "Zoom"},
		{"copy_mode", "Copy mode"}, {"edit_scrollback", "Output in editor"},
		{"clear_pane", "Clear screen"}, {actSaveSnippet, "Save as snippet"},
		{"rename_pane", "Rename pane"}, {"resize_mode", "Resize mode"}, {actClosePane, "Close pane"},
	}},
	{"Move and resize", []narrowAction{
		{"cycle_pane_next", "Next pane"}, {"cycle_pane_previous", "Previous pane"}, {"last_pane", "Last pane"},
		{"focus_pane_left", "Focus left"}, {"focus_pane_down", "Focus down"},
		{"focus_pane_up", "Focus up"}, {"focus_pane_right", "Focus right"},
		{"swap_pane_left", "Swap left"}, {"swap_pane_down", "Swap down"},
		{"swap_pane_up", "Swap up"}, {"swap_pane_right", "Swap right"},
		{"resize_pane_left", "Resize left"}, {"resize_pane_down", "Resize down"},
		{"resize_pane_up", "Resize up"}, {"resize_pane_right", "Resize right"},
		{"even_panes", "Even out the row"},
	}},
	{"Tab", []narrowAction{
		{actNextTab, "Next tab"}, {actPrevTab, "Previous tab"}, {"rename_tab", "Rename tab"},
		{"move_tab_previous", "Move to front"}, {"move_tab_next", "Move to back"}, {"close_tab", "Close tab"},
	}},
	{"Space", []narrowAction{
		{"workspace_picker", "Choose a space"}, {"previous_workspace", "Previous space"},
		{"next_workspace", "Next space"}, {"rename_workspace", "Rename space"}, {"close_workspace", "Close space"},
		{"new_worktree", "New worktree..."}, {"open_worktree", "Open worktree..."},
		{"remove_worktree", "Delete worktree checkout..."},
	}},
}

// narrowDirect are the further lines of the switcher itself.
var narrowDirect = []narrowAction{
	{"goto", "Go to"}, {"snippets", "Snippets"}, {"previous_agent", "Previous agent"}, {"next_agent", "Next agent"},
	{"open_notification_target", "Go to notification"}, {"transfers", "Transfers"}, {"fullscreen", "Full screen"},
	{"help", "Keys"}, {"reload_config", "Reload config"}, {"doctor", doctorTitle}, {"update", ""}, {actDetach, "Detach"},
}

func (m *Model) openSubmenu(menu narrowMenu) {
	var entries []entry
	if menu.name == "Pane" {
		entries = m.promptEntries(m.client.Focused())
	}
	for _, a := range menu.actions {
		entries = append(entries, entry{a.label, func(m *Model) { m.do(a.action) }})
	}
	m.openMenu(0, 0, nil, entries)
}

// openCommands lists the own commands.
func (m *Model) openCommands() {
	var entries []entry
	for i, c := range m.keymap().Commands {
		entries = append(entries, entry{clean(commandLabel(c), false), func(m *Model) {
			m.perform(config.Target{Action: config.CommandAction, Index: i + 1})
		}})
	}
	m.openMenu(0, 0, nil, entries)
}
