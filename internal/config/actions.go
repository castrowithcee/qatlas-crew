package config

// Group is a heading of the key list.
type Group string

const (
	Everywhere    Group = "Everywhere"
	SpacesAndTabs Group = "Spaces and tabs"
	Panes         Group = "Panes"
)

// Groups are all of them in the order of the key list.
var Groups = []Group{Everywhere, SpacesAndTabs, Panes}

// Action is something a key can do. The names are those of herdr where it has
// the action. Defaults are bindings as in config.yaml.
type Action struct {
	Name     string
	Group    Group
	Defaults []string
	Help     string
	Indexed  bool // takes a number from 1 to 9
	Navigate bool // a plain key that acts only in the mode of workspace_picker
}

// Actions is the one list of all actions, in the order the key list has within a group.
var Actions = []Action{
	{Name: "split_vertical", Group: Panes, Defaults: []string{"prefix+v"}, Help: "Split right"},
	{Name: "split_horizontal", Group: Panes, Defaults: []string{"prefix+minus"}, Help: "Split down"},
	{Name: "focus_pane_left", Group: Panes, Defaults: []string{"prefix+h", "prefix+left"}, Help: "Focus the pane on the left"},
	{Name: "focus_pane_down", Group: Panes, Defaults: []string{"prefix+j", "prefix+down"}, Help: "Focus the pane below"},
	{Name: "focus_pane_up", Group: Panes, Defaults: []string{"prefix+k", "prefix+up"}, Help: "Focus the pane above"},
	{Name: "focus_pane_right", Group: Panes, Defaults: []string{"prefix+l", "prefix+right"}, Help: "Focus the pane on the right"},
	{Name: "cycle_pane_next", Group: Panes, Defaults: []string{"prefix+tab"}, Help: "Focus the next pane"},
	{Name: "cycle_pane_previous", Group: Panes, Defaults: []string{"prefix+shift+tab"}, Help: "Focus the previous pane"},
	{Name: "last_pane", Group: Panes, Help: "Focus the last used pane"},
	{Name: "swap_pane_left", Group: Panes, Defaults: []string{"prefix+shift+h"}, Help: "Swap with the pane on the left"},
	{Name: "swap_pane_down", Group: Panes, Defaults: []string{"prefix+shift+j"}, Help: "Swap with the pane below"},
	{Name: "swap_pane_up", Group: Panes, Defaults: []string{"prefix+shift+k"}, Help: "Swap with the pane above"},
	{Name: "swap_pane_right", Group: Panes, Defaults: []string{"prefix+shift+l"}, Help: "Swap with the pane on the right"},
	{Name: "zoom", Group: Panes, Defaults: []string{"prefix+z"}, Help: "Zoom the pane"},
	{Name: "resize_mode", Group: Panes, Defaults: []string{"prefix+r"}, Help: "Resize the pane"},
	{Name: "resize_pane_left", Group: Panes, Help: "Resize the pane to the left"},
	{Name: "resize_pane_down", Group: Panes, Help: "Resize the pane downwards"},
	{Name: "resize_pane_up", Group: Panes, Help: "Resize the pane upwards"},
	{Name: "resize_pane_right", Group: Panes, Help: "Resize the pane to the right"},
	{Name: "copy_mode", Group: Panes, Defaults: []string{"prefix+["}, Help: "Copy mode"},
	{Name: "edit_scrollback", Group: Panes, Defaults: []string{"prefix+e"}, Help: "Open the output in your editor"},
	{Name: "clear_pane", Group: Panes, Help: "Clear the screen"},
	{Name: "rename_pane", Group: Panes, Defaults: []string{"prefix+shift+p"}, Help: "Rename the pane"},
	{Name: "close_pane", Group: Panes, Defaults: []string{"prefix+x"}, Help: "Close the pane"},
	{Name: "new_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+c"}, Help: "New tab"},
	{Name: "next_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+n"}, Help: "Next tab"},
	{Name: "previous_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+p"}, Help: "Previous tab"},
	{Name: "switch_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+1..9"}, Help: "Tab by number", Indexed: true},
	{Name: "rename_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+t"}, Help: "Rename the tab"},
	{Name: "move_tab_previous", Group: SpacesAndTabs, Help: "Move the tab to the front"},
	{Name: "move_tab_next", Group: SpacesAndTabs, Help: "Move the tab to the back"},
	{Name: "close_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+x"}, Help: "Close the tab"},
	{Name: "new_workspace", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+n"}, Help: "New space"},
	{Name: "workspace_picker", Group: SpacesAndTabs, Defaults: []string{"prefix+w"}, Help: "Navigate spaces and panes"},
	{Name: "previous_workspace", Group: SpacesAndTabs, Help: "Previous space"},
	{Name: "next_workspace", Group: SpacesAndTabs, Help: "Next space"},
	{Name: "navigate_workspace_up", Group: SpacesAndTabs, Defaults: []string{"up"}, Help: "Navigate mode: space above", Navigate: true},
	{Name: "navigate_workspace_down", Group: SpacesAndTabs, Defaults: []string{"down"}, Help: "Navigate mode: space below", Navigate: true},
	{Name: "navigate_pane_left", Group: SpacesAndTabs, Defaults: []string{"h"}, Help: "Navigate mode: pane on the left", Navigate: true},
	{Name: "navigate_pane_down", Group: SpacesAndTabs, Defaults: []string{"j"}, Help: "Navigate mode: pane below", Navigate: true},
	{Name: "navigate_pane_up", Group: SpacesAndTabs, Defaults: []string{"k"}, Help: "Navigate mode: pane above", Navigate: true},
	{Name: "navigate_pane_right", Group: SpacesAndTabs, Defaults: []string{"l"}, Help: "Navigate mode: pane on the right", Navigate: true},
	{Name: "switch_workspace", Group: SpacesAndTabs, Help: "Space by number", Indexed: true},
	{Name: "rename_workspace", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+w"}, Help: "Rename the space"},
	{Name: "close_workspace", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+d"}, Help: "Close the space"},
	{Name: "new_worktree", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+g"}, Help: "New worktree"},
	{Name: "open_worktree", Group: SpacesAndTabs, Help: "Open a worktree"},
	{Name: "remove_worktree", Group: SpacesAndTabs, Help: "Delete the worktree checkout"},
	{Name: "previous_agent", Group: SpacesAndTabs, Help: "Previous agent"},
	{Name: "next_agent", Group: SpacesAndTabs, Help: "Next agent"},
	{Name: "focus_agent", Group: SpacesAndTabs, Help: "Agent by number", Indexed: true},
	{Name: "help", Group: Everywhere, Defaults: []string{"prefix+?"}, Help: "All keys"},
	{Name: "settings", Group: Everywhere, Defaults: []string{"prefix+s"}, Help: "Settings"},
	{Name: "goto", Group: Everywhere, Defaults: []string{"prefix+g"}, Help: "Go to a space or pane"},
	{Name: "snippets", Group: Everywhere, Defaults: []string{"prefix+&"}, Help: "Snippets"},
	{Name: "toggle_sidebar", Group: Everywhere, Defaults: []string{"prefix+b"}, Help: "Show or hide the sidebar"},
	{Name: "fullscreen", Group: Everywhere, Defaults: []string{"prefix+f"}, Help: "Full screen"},
	{Name: "cycle_area", Group: Everywhere, Defaults: []string{"prefix+a"}, Help: "Next area"},
	{Name: "toggle_area_beside", Group: Everywhere, Defaults: []string{"prefix+d"}, Help: "Area beside the panes"},
	{Name: "open_notification_target", Group: Everywhere, Defaults: []string{"prefix+o"}, Help: "Go to the pane of the notification"},
	{Name: "reload_config", Group: Everywhere, Defaults: []string{"prefix+shift+r"}, Help: "Read the settings file again"},
	{Name: "update", Group: Everywhere, Help: "Update qcrew"},
	{Name: "detach", Group: Everywhere, Defaults: []string{"prefix+q"}, Help: "Detach, programs go on"},
}

func actionByName(name string) (Action, bool) {
	for _, a := range Actions {
		if a.Name == name {
			return a, true
		}
	}
	return Action{}, false
}
