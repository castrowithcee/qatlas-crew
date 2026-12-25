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
	Desc     string // what it does, for the list of actions
	Indexed  bool   // takes a number from 1 to 9
	Navigate bool   // a plain key that acts only in the mode of workspace_picker
}

// Actions is the one list of all actions, in the order the key list has within a group.
var Actions = []Action{
	{Name: "split_vertical", Group: Panes, Defaults: []string{"prefix+v"}, Help: "Split right", Desc: "A new pane beside this one"},
	{Name: "split_horizontal", Group: Panes, Defaults: []string{"prefix+minus"}, Help: "Split down", Desc: "A new pane below this one"},
	{Name: "focus_pane_left", Group: Panes, Defaults: []string{"prefix+h", "prefix+left"}, Help: "Focus the pane on the left", Desc: "Move the keyboard left"},
	{Name: "focus_pane_down", Group: Panes, Defaults: []string{"prefix+j", "prefix+down"}, Help: "Focus the pane below", Desc: "Move the keyboard down"},
	{Name: "focus_pane_up", Group: Panes, Defaults: []string{"prefix+k", "prefix+up"}, Help: "Focus the pane above", Desc: "Move the keyboard up"},
	{Name: "focus_pane_right", Group: Panes, Defaults: []string{"prefix+l", "prefix+right"}, Help: "Focus the pane on the right", Desc: "Move the keyboard right"},
	{Name: "cycle_pane_next", Group: Panes, Defaults: []string{"prefix+tab"}, Help: "Focus the next pane", Desc: "Go round the panes of the tab"},
	{Name: "cycle_pane_previous", Group: Panes, Defaults: []string{"prefix+shift+tab"}, Help: "Focus the previous pane", Desc: "Go round the panes backwards"},
	{Name: "last_pane", Group: Panes, Help: "Focus the last used pane", Desc: "Back to the pane before"},
	{Name: "swap_pane_left", Group: Panes, Defaults: []string{"prefix+shift+h"}, Help: "Swap with the pane on the left", Desc: "The two panes change places"},
	{Name: "swap_pane_down", Group: Panes, Defaults: []string{"prefix+shift+j"}, Help: "Swap with the pane below", Desc: "The two panes change places"},
	{Name: "swap_pane_up", Group: Panes, Defaults: []string{"prefix+shift+k"}, Help: "Swap with the pane above", Desc: "The two panes change places"},
	{Name: "swap_pane_right", Group: Panes, Defaults: []string{"prefix+shift+l"}, Help: "Swap with the pane on the right", Desc: "The two panes change places"},
	{Name: "zoom", Group: Panes, Defaults: []string{"prefix+z"}, Help: "Zoom the pane", Desc: "One pane fills the tab, and back"},
	{Name: "resize_mode", Group: Panes, Defaults: []string{"prefix+r"}, Help: "Resize the pane", Desc: "Change the size with the arrow keys"},
	{Name: "resize_pane_left", Group: Panes, Help: "Resize the pane to the left", Desc: "Move the border"},
	{Name: "resize_pane_down", Group: Panes, Help: "Resize the pane downwards", Desc: "Move the border"},
	{Name: "resize_pane_up", Group: Panes, Help: "Resize the pane upwards", Desc: "Move the border"},
	{Name: "resize_pane_right", Group: Panes, Help: "Resize the pane to the right", Desc: "Move the border"},
	{Name: "copy_mode", Group: Panes, Defaults: []string{"prefix+["}, Help: "Copy mode", Desc: "Select and copy output with keys"},
	{Name: "edit_scrollback", Group: Panes, Defaults: []string{"prefix+e"}, Help: "Open the output in your editor", Desc: "All output as a text file"},
	{Name: "clear_pane", Group: Panes, Help: "Clear the screen", Desc: "Removes what the pane shows"},
	{Name: "rename_pane", Group: Panes, Defaults: []string{"prefix+shift+p"}, Help: "Rename the pane", Desc: "Give the pane a name"},
	{Name: "close_pane", Group: Panes, Defaults: []string{"prefix+x"}, Help: "Close the pane", Desc: "Ends the program in it"},
	{Name: "new_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+c"}, Help: "New tab", Desc: "In this space"},
	{Name: "next_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+n"}, Help: "Next tab", Desc: "Of this space"},
	{Name: "previous_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+p"}, Help: "Previous tab", Desc: "Of this space"},
	{Name: "switch_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+1..9"}, Help: "Tab by number", Desc: "Show that tab", Indexed: true},
	{Name: "rename_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+t"}, Help: "Rename the tab", Desc: "Give the tab a name"},
	{Name: "move_tab_previous", Group: SpacesAndTabs, Help: "Move the tab to the front", Desc: "One place to the left"},
	{Name: "move_tab_next", Group: SpacesAndTabs, Help: "Move the tab to the back", Desc: "One place to the right"},
	{Name: "close_tab", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+x"}, Help: "Close the tab", Desc: "Ends the programs in it"},
	{Name: "new_workspace", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+n"}, Help: "New space", Desc: "A folder on this or another machine"},
	{Name: "workspace_picker", Group: SpacesAndTabs, Defaults: []string{"prefix+w"}, Help: "Navigate spaces and panes", Desc: "Keys move through the list"},
	{Name: "previous_workspace", Group: SpacesAndTabs, Help: "Previous space", Desc: "In the list"},
	{Name: "next_workspace", Group: SpacesAndTabs, Help: "Next space", Desc: "In the list"},
	{Name: "navigate_workspace_up", Group: SpacesAndTabs, Defaults: []string{"up"}, Help: "Navigate mode: space above", Desc: "Mark the space above", Navigate: true},
	{Name: "navigate_workspace_down", Group: SpacesAndTabs, Defaults: []string{"down"}, Help: "Navigate mode: space below", Desc: "Mark the space below", Navigate: true},
	{Name: "navigate_pane_left", Group: SpacesAndTabs, Defaults: []string{"h"}, Help: "Navigate mode: pane on the left", Desc: "Keys move through the panes", Navigate: true},
	{Name: "navigate_pane_down", Group: SpacesAndTabs, Defaults: []string{"j"}, Help: "Navigate mode: pane below", Desc: "Keys move through the panes", Navigate: true},
	{Name: "navigate_pane_up", Group: SpacesAndTabs, Defaults: []string{"k"}, Help: "Navigate mode: pane above", Desc: "Keys move through the panes", Navigate: true},
	{Name: "navigate_pane_right", Group: SpacesAndTabs, Defaults: []string{"l"}, Help: "Navigate mode: pane on the right", Desc: "Keys move through the panes", Navigate: true},
	{Name: "switch_workspace", Group: SpacesAndTabs, Help: "Space by number", Desc: "Show that space", Indexed: true},
	{Name: "rename_workspace", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+w"}, Help: "Rename the space", Desc: "Give the space a name"},
	{Name: "close_workspace", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+d"}, Help: "Close the space", Desc: "Ends the programs in it"},
	{Name: "new_worktree", Group: SpacesAndTabs, Defaults: []string{"prefix+shift+g"}, Help: "New worktree", Desc: "A branch in a folder of its own"},
	{Name: "open_worktree", Group: SpacesAndTabs, Help: "Open a worktree", Desc: "Add an existing checkout"},
	{Name: "remove_worktree", Group: SpacesAndTabs, Help: "Delete the worktree checkout", Desc: "Removes the folder"},
	{Name: "previous_agent", Group: SpacesAndTabs, Help: "Previous agent", Desc: "In the list of agents"},
	{Name: "next_agent", Group: SpacesAndTabs, Help: "Next agent", Desc: "In the list of agents"},
	{Name: "focus_agent", Group: SpacesAndTabs, Help: "Agent by number", Desc: "Show that agent", Indexed: true},
	{Name: "help", Group: Everywhere, Defaults: []string{"prefix+?"}, Help: "All keys", Desc: "And how to work with the mouse"},
	{Name: "settings", Group: Everywhere, Defaults: []string{"prefix+s"}, Help: "Settings", Desc: "Looks, keys and behavior"},
	{Name: "goto", Group: Everywhere, Defaults: []string{"prefix+g"}, Help: "Go to a space or pane", Desc: "All spaces, tabs and agents"},
	{Name: "snippets", Group: Everywhere, Defaults: []string{"prefix+&"}, Help: "Snippets", Desc: "Insert, run and manage"},
	{Name: "toggle_sidebar", Group: Everywhere, Defaults: []string{"prefix+b"}, Help: "Show or hide the sidebar", Desc: "The list of spaces and agents"},
	{Name: "fullscreen", Group: Everywhere, Defaults: []string{"prefix+f"}, Help: "Full screen", Desc: "Only the terminals, and back"},
	{Name: "cycle_area", Group: Everywhere, Defaults: []string{"prefix+a"}, Help: "Next area", Desc: "Overview, Files or Git"},
	{Name: "toggle_area_beside", Group: Everywhere, Defaults: []string{"prefix+d"}, Help: "Area beside the panes", Desc: "Or over the whole width"},
	{Name: "open_notification_target", Group: Everywhere, Defaults: []string{"prefix+o"}, Help: "Go to the pane of the notification", Desc: "Where the last notice came from"},
	{Name: "reload_config", Group: Everywhere, Defaults: []string{"prefix+shift+r"}, Help: "Read the settings file again", Desc: "After you have changed it"},
	{Name: "update", Group: Everywhere, Help: "Update qcrew", Desc: "Get the newest version"},
	{Name: "detach", Group: Everywhere, Defaults: []string{"prefix+q"}, Help: "Detach, programs go on", Desc: "Programs go on"},
}

func actionByName(name string) (Action, bool) {
	for _, a := range Actions {
		if a.Name == name {
			return a, true
		}
	}
	return Action{}, false
}
