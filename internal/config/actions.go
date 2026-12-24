package config

// Action is something a key can do. The names are those of herdr where it has
// the action. Defaults are bindings as in config.yaml.
type Action struct {
	Name     string
	Defaults []string
	Help     string
	Indexed  bool // takes a number from 1 to 9
	Hidden   bool // there is nothing to show yet, so the key list leaves it out
	Navigate bool // a plain key that acts only in the mode of workspace_picker
}

// Actions is the one list of all actions, in the order of the key list.
var Actions = []Action{
	{Name: "split_vertical", Defaults: []string{"prefix+v"}, Help: "Split right"},
	{Name: "split_horizontal", Defaults: []string{"prefix+minus"}, Help: "Split down"},
	{Name: "focus_pane_left", Defaults: []string{"prefix+h", "prefix+left"}, Help: "Focus the pane on the left"},
	{Name: "focus_pane_down", Defaults: []string{"prefix+j", "prefix+down"}, Help: "Focus the pane below"},
	{Name: "focus_pane_up", Defaults: []string{"prefix+k", "prefix+up"}, Help: "Focus the pane above"},
	{Name: "focus_pane_right", Defaults: []string{"prefix+l", "prefix+right"}, Help: "Focus the pane on the right"},
	{Name: "cycle_pane_next", Defaults: []string{"prefix+tab"}, Help: "Focus the next pane"},
	{Name: "cycle_pane_previous", Defaults: []string{"prefix+shift+tab"}, Help: "Focus the previous pane"},
	{Name: "last_pane", Help: "Focus the last used pane"},
	{Name: "swap_pane_left", Defaults: []string{"prefix+shift+h"}, Help: "Swap with the pane on the left"},
	{Name: "swap_pane_down", Defaults: []string{"prefix+shift+j"}, Help: "Swap with the pane below"},
	{Name: "swap_pane_up", Defaults: []string{"prefix+shift+k"}, Help: "Swap with the pane above"},
	{Name: "swap_pane_right", Defaults: []string{"prefix+shift+l"}, Help: "Swap with the pane on the right"},
	{Name: "zoom", Defaults: []string{"prefix+z"}, Help: "Zoom the pane"},
	{Name: "resize_mode", Defaults: []string{"prefix+r"}, Help: "Resize mode"},
	{Name: "resize_pane_left", Help: "Resize the pane to the left"},
	{Name: "resize_pane_down", Help: "Resize the pane downwards"},
	{Name: "resize_pane_up", Help: "Resize the pane upwards"},
	{Name: "resize_pane_right", Help: "Resize the pane to the right"},
	{Name: "copy_mode", Defaults: []string{"prefix+["}, Help: "Copy mode"},
	{Name: "edit_scrollback", Defaults: []string{"prefix+e"}, Help: "Open the output in your editor"},
	{Name: "rename_pane", Defaults: []string{"prefix+shift+p"}, Help: "Rename the pane"},
	{Name: "close_pane", Defaults: []string{"prefix+x"}, Help: "Close the pane"},
	{Name: "new_tab", Defaults: []string{"prefix+c"}, Help: "New tab"},
	{Name: "next_tab", Defaults: []string{"prefix+n"}, Help: "Next tab"},
	{Name: "previous_tab", Defaults: []string{"prefix+p"}, Help: "Previous tab"},
	{Name: "switch_tab", Defaults: []string{"prefix+1..9"}, Help: "Tab by number", Indexed: true},
	{Name: "rename_tab", Defaults: []string{"prefix+shift+t"}, Help: "Rename the tab"},
	{Name: "move_tab_previous", Help: "Move the tab to the front"},
	{Name: "move_tab_next", Help: "Move the tab to the back"},
	{Name: "close_tab", Defaults: []string{"prefix+shift+x"}, Help: "Close the tab"},
	{Name: "new_workspace", Defaults: []string{"prefix+shift+n"}, Help: "New space"},
	{Name: "workspace_picker", Defaults: []string{"prefix+w"}, Help: "Navigate spaces and panes"},
	{Name: "previous_workspace", Help: "Previous space"},
	{Name: "next_workspace", Help: "Next space"},
	{Name: "navigate_workspace_up", Defaults: []string{"up"}, Help: "Navigate mode: space above", Navigate: true},
	{Name: "navigate_workspace_down", Defaults: []string{"down"}, Help: "Navigate mode: space below", Navigate: true},
	{Name: "navigate_pane_left", Defaults: []string{"h"}, Help: "Navigate mode: pane on the left", Navigate: true},
	{Name: "navigate_pane_down", Defaults: []string{"j"}, Help: "Navigate mode: pane below", Navigate: true},
	{Name: "navigate_pane_up", Defaults: []string{"k"}, Help: "Navigate mode: pane above", Navigate: true},
	{Name: "navigate_pane_right", Defaults: []string{"l"}, Help: "Navigate mode: pane on the right", Navigate: true},
	{Name: "switch_workspace", Help: "Space by number", Indexed: true},
	{Name: "rename_workspace", Defaults: []string{"prefix+shift+w"}, Help: "Rename the space"},
	{Name: "close_workspace", Defaults: []string{"prefix+shift+d"}, Help: "Close the space"},
	{Name: "new_worktree", Defaults: []string{"prefix+shift+g"}, Help: "New worktree"},
	{Name: "open_worktree", Help: "Open a worktree"},
	{Name: "remove_worktree", Help: "Delete the worktree checkout"},
	{Name: "previous_agent", Help: "Previous agent"},
	{Name: "next_agent", Help: "Next agent"},
	{Name: "focus_agent", Help: "Agent by number", Indexed: true},
	{Name: "open_notification_target", Defaults: []string{"prefix+o"}, Help: "Go to the pane of the notification"},
	{Name: "toggle_sidebar", Defaults: []string{"prefix+b"}, Help: "Show or hide the sidebar"},
	{Name: "fullscreen", Defaults: []string{"prefix+f"}, Help: "Full screen"},
	{Name: "cycle_area", Defaults: []string{"prefix+a"}, Help: "Next area"},
	{Name: "toggle_area_beside", Defaults: []string{"prefix+d"}, Help: "Area beside the panes"},
	{Name: "reload_config", Defaults: []string{"prefix+shift+r"}, Help: "Reload config"},
	{Name: "help", Defaults: []string{"prefix+?"}, Help: "Keys"},
	{Name: "update", Help: "Update qcrew"},
	{Name: "detach", Defaults: []string{"prefix+q"}, Help: "Detach"},
	{Name: "settings", Defaults: []string{"prefix+s"}, Help: "Settings"},
	{Name: "goto", Defaults: []string{"prefix+g"}, Help: "Navigator", Hidden: true},
}

func actionByName(name string) (Action, bool) {
	for _, a := range Actions {
		if a.Name == name {
			return a, true
		}
	}
	return Action{}, false
}
