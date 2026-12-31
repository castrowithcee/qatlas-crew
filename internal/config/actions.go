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
	Also     string // more words that find it
	Indexed  bool   // takes a number from 1 to 9
	Navigate bool   // a plain key that acts only in the mode of workspace_picker
}

// Actions is the one list of all actions, in the order the key list has within a group.
var Actions = []Action{
	{Name: "split_vertical", Group: Panes, Help: "Split right", Desc: "A new terminal in a group to the right"},
	{Name: "split_left", Group: Panes, Help: "Split left", Desc: "A new terminal in a group to the left"},
	{Name: "split_up", Group: Panes, Help: "Split up", Desc: "A new terminal in a group above"},
	{Name: "split_horizontal", Group: Panes, Help: "Split down", Desc: "A new terminal in a group below"},
	{Name: "focus_pane_left", Group: Panes, Help: "Focus the group on the left", Desc: "Move the keyboard left"},
	{Name: "focus_pane_down", Group: Panes, Help: "Focus the group below", Desc: "Move the keyboard down"},
	{Name: "focus_pane_up", Group: Panes, Help: "Focus the group above", Desc: "Move the keyboard up"},
	{Name: "focus_pane_right", Group: Panes, Help: "Focus the group on the right", Desc: "Move the keyboard right"},
	{Name: "cycle_pane_next", Group: Panes, Help: "Focus the next group", Desc: "Go round the groups"},
	{Name: "cycle_pane_previous", Group: Panes, Help: "Focus the previous group", Desc: "Go round the groups backwards"},
	{Name: "last_pane", Group: Panes, Help: "Focus the last used group", Desc: "Back to the group before"},
	{Name: "swap_pane_left", Group: Panes, Help: "Swap with the group on the left", Desc: "The two groups change places"},
	{Name: "swap_pane_down", Group: Panes, Help: "Swap with the group below", Desc: "The two groups change places"},
	{Name: "swap_pane_up", Group: Panes, Help: "Swap with the group above", Desc: "The two groups change places"},
	{Name: "swap_pane_right", Group: Panes, Help: "Swap with the group on the right", Desc: "The two groups change places"},
	{Name: "zoom", Group: Panes, Help: "Zoom the group", Desc: "One group fills the space, and back"},
	{Name: "resize_mode", Group: Panes, Help: "Resize the group", Desc: "Change the size with the arrow keys"},
	{Name: "resize_pane_left", Group: Panes, Help: "Resize the group to the left", Desc: "Move the border"},
	{Name: "resize_pane_down", Group: Panes, Help: "Resize the group downwards", Desc: "Move the border"},
	{Name: "resize_pane_up", Group: Panes, Help: "Resize the group upwards", Desc: "Move the border"},
	{Name: "resize_pane_right", Group: Panes, Help: "Resize the group to the right", Desc: "Move the border"},
	{Name: "even_panes", Group: Panes, Help: "Even out the row", Desc: "Same size for the groups in this row"},
	{Name: "copy_mode", Group: Panes, Help: "Copy mode", Desc: "Select and copy output with keys"},
	{Name: "edit_scrollback", Group: Panes, Help: "Open the output in your editor", Desc: "All output as a text file"},
	{Name: "clear_pane", Group: Panes, Help: "Clear the screen", Desc: "Removes what the pane shows"},
	{Name: "put_in_terminal", Group: Panes, Help: "Put in a terminal", Desc: "The selected text, in a free terminal, not sent"},
	{Name: "save_snippet", Group: Panes, Help: "Save as snippet", Desc: "The selected text, or an empty form"},
	{Name: "rename_pane", Group: Panes, Help: "Rename the pane", Desc: "Give the pane a name"},
	{Name: "close_pane", Group: Panes, Help: "Close the pane", Desc: "Ends the program in it"},
	{Name: "new_tab", Group: SpacesAndTabs, Help: "New tab", Desc: "In this space"},
	{Name: "new_agent", Group: SpacesAndTabs, Help: "New agent", Desc: "One of those on this machine, in this space"},
	{Name: "next_tab", Group: SpacesAndTabs, Help: "Next tab", Desc: "Of this space"},
	{Name: "previous_tab", Group: SpacesAndTabs, Help: "Previous tab", Desc: "Of this space"},
	{Name: "switch_tab", Group: SpacesAndTabs, Help: "Tab by number", Desc: "Show that tab", Indexed: true},
	{Name: "rename_tab", Group: SpacesAndTabs, Help: "Rename the tab", Desc: "Give the tab a name"},
	{Name: "move_tab_previous", Group: SpacesAndTabs, Help: "Move the tab to the front", Desc: "One place to the left"},
	{Name: "move_tab_next", Group: SpacesAndTabs, Help: "Move the tab to the back", Desc: "One place to the right"},
	{Name: "close_tab", Group: SpacesAndTabs, Help: "Close the tab", Desc: "Ends the programs in it"},
	{Name: "new_workspace", Group: SpacesAndTabs, Help: "New space", Desc: "A folder on this or another machine"},
	{Name: "clone_repository", Group: SpacesAndTabs, Help: "Clone repository…", Desc: "From GitHub or any git server, opened as a space"},
	{Name: "workspace_picker", Group: SpacesAndTabs, Help: "Navigate spaces and groups", Desc: "Keys move through the list"},
	{Name: "previous_workspace", Group: SpacesAndTabs, Help: "Previous space", Desc: "In the list"},
	{Name: "next_workspace", Group: SpacesAndTabs, Help: "Next space", Desc: "In the list"},
	{Name: "navigate_workspace_up", Group: SpacesAndTabs, Defaults: []string{"up"}, Help: "Navigate mode: space above", Desc: "Mark the space above", Navigate: true},
	{Name: "navigate_workspace_down", Group: SpacesAndTabs, Defaults: []string{"down"}, Help: "Navigate mode: space below", Desc: "Mark the space below", Navigate: true},
	{Name: "navigate_pane_left", Group: SpacesAndTabs, Defaults: []string{"h"}, Help: "Navigate mode: group on the left", Desc: "Keys move through the groups", Navigate: true},
	{Name: "navigate_pane_down", Group: SpacesAndTabs, Defaults: []string{"j"}, Help: "Navigate mode: group below", Desc: "Keys move through the groups", Navigate: true},
	{Name: "navigate_pane_up", Group: SpacesAndTabs, Defaults: []string{"k"}, Help: "Navigate mode: group above", Desc: "Keys move through the groups", Navigate: true},
	{Name: "navigate_pane_right", Group: SpacesAndTabs, Defaults: []string{"l"}, Help: "Navigate mode: group on the right", Desc: "Keys move through the groups", Navigate: true},
	{Name: "switch_workspace", Group: SpacesAndTabs, Help: "Space by number", Desc: "Show that space", Indexed: true},
	{Name: "rename_workspace", Group: SpacesAndTabs, Help: "Rename the space", Desc: "Give the space a name"},
	{Name: "close_workspace", Group: SpacesAndTabs, Help: "Close the space", Desc: "Ends the programs in it"},
	{Name: "new_worktree", Group: SpacesAndTabs, Help: "New worktree", Desc: "A branch in a folder of its own"},
	{Name: "open_worktree", Group: SpacesAndTabs, Help: "Open a worktree", Desc: "Add an existing checkout"},
	{Name: "remove_worktree", Group: SpacesAndTabs, Help: "Delete the worktree checkout", Desc: "Removes the folder"},
	{Name: "previous_agent", Group: SpacesAndTabs, Help: "Previous agent", Desc: "In the list of agents"},
	{Name: "next_agent", Group: SpacesAndTabs, Help: "Next agent", Desc: "In the list of agents"},
	{Name: "focus_agent", Group: SpacesAndTabs, Help: "Agent by number", Desc: "Show that agent", Indexed: true},
	{Name: "help", Group: Everywhere, Help: "All keys", Desc: "And how to work with the mouse"},
	{Name: "tour", Group: Everywhere, Help: "Take the tour", Desc: "What stands where, in a minute"},
	{Name: "settings", Group: Everywhere, Help: "Settings", Desc: "Looks, keys and behavior"},
	{Name: "goto", Group: Everywhere, Help: "Go to a space or pane", Desc: "All spaces, tabs and agents"},
	{Name: "snippets", Group: Everywhere, Help: "Snippets", Desc: "Insert, run and manage"},
	{Name: "all_files", Group: Everywhere, Help: "All files", Desc: "Every folder on every machine, apart from the space", Also: "browse disk"},
	{Name: "transfers", Group: Everywhere, Help: "Transfers", Desc: "Files being copied between folders and machines"},
	{Name: "clones", Group: Everywhere, Help: "Clones", Desc: "Repositories being cloned"},
	{Name: "toggle_sidebar", Group: Everywhere, Help: "Collapse or expand the sidebar", Desc: "The list of spaces and agents",
		Also: "show hide"},
	{Name: "fullscreen", Group: Everywhere, Help: "Full screen", Desc: "Only the terminals, and back"},
	{Name: "full_width", Group: Everywhere, Help: "Full width", Desc: "Overview, Files or Git over the whole space, and back"},
	{Name: "cycle_area", Group: Everywhere, Help: "Next area", Desc: "Overview, Files or Git"},
	{Name: "toggle_second_sidebar", Group: Everywhere, Help: "Collapse or expand the second sidebar",
		Desc: "Overview, Files and Git, all at once", Also: "show hide right"},
	{Name: "open_notification_target", Group: Everywhere, Help: "Go to the pane of the notification", Desc: "Where the last notice came from"},
	{Name: "reload_config", Group: Everywhere, Help: "Read the settings file again", Desc: "After you have changed it"},
	{Name: "doctor", Group: Everywhere, Help: "Doctor", Desc: "Check the setup and repair it"},
	{Name: "leftovers", Group: Everywhere, Help: "Leftover processes", Desc: "What terminals left running"},
	{Name: "trash", Group: Everywhere, Help: "Trash", Desc: "What was deleted on this machine", Also: "restore empty deleted"},
	{Name: "session", Group: Everywhere, Help: "Session", Desc: "Switch, start, restart, stop or delete"},
	{Name: "update", Group: Everywhere, Help: "Update qcrew", Desc: "Get the newest version"},
	{Name: "detach", Group: Everywhere, Help: "Detach, programs go on", Desc: "Programs go on"},
}

// gone are the actions of earlier versions, with what there is instead.
var gone = map[string]string{
	"toggle_area_beside": "Overview, Files and Git are in the right sidebar now",
}

// IsGlobal reports an action that is about no space, tab or pane.
func IsGlobal(name string) bool {
	a, ok := actionByName(name)
	return ok && a.Group == Everywhere
}

func actionByName(name string) (Action, bool) {
	for _, a := range Actions {
		if a.Name == name {
			return a, true
		}
	}
	return Action{}, false
}
