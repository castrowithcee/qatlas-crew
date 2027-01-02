package look

import (
	"maps"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/tuitest"
)

// meanings are the labels of actionIcons that mean something the table of the kit has an icon for.
var meanings = map[tui.Meaning][]string{
	tui.MeaningOverview:  {"Overview"},
	tui.MeaningFiles:     {"Files"},
	tui.MeaningGit:       {"Git"},
	tui.MeaningBranches:  {"Branches"},
	tui.MeaningTerminal:  {"Terminal", "With terminal"},
	tui.MeaningMachines:  {"Machines"},
	tui.MeaningSettings:  {"Settings", "Sidebar settings"},
	tui.MeaningSnippets:  {"Snippets"},
	tui.MeaningDoctor:    {"Doctor"},
	tui.MeaningTransfers: {"Transfers"},

	tui.MeaningActions:    {"Actions"},
	tui.MeaningApply:      {"Apply", "Apply and keep"},
	tui.MeaningBack:       {"Back", "Back to space", "Back to the list"},
	tui.MeaningCheck:      {"Check server key"},
	tui.MeaningClear:      {"Clear filter", "Clear the screen", "Clear pane name", "Clear screen"},
	tui.MeaningClone:      {"Clone repository", "Clones"},
	tui.MeaningClose:      {"Cancel compare", "Close", "Close the pane", "Close the tab", "Close the view", "Close the space", "Close pane", "Close tab", "Close space"},
	tui.MeaningCollapse:   {"Collapse"},
	tui.MeaningColumns:    {"Columns"},
	tui.MeaningCommit:     {"Commit", "Amend last commit"},
	tui.MeaningCopy:       {"Copy", "Copy path", "Copy paths", "Copy hash", "Copy all", "Copy report", "Copy mode", "Copy name", "Copy list", "Copy this line"},
	tui.MeaningDelete:     {"Delete", "Drop", "Remove", "Delete the worktree checkout", "Delete for good"},
	tui.MeaningDetails:    {"Details", "Show commit"},
	tui.MeaningDiff:       {"Diff", "Show diff"},
	tui.MeaningDiscard:    {"Discard", "Discard changes", "Discard message"},
	tui.MeaningDisconnect: {"Disconnect"},
	tui.MeaningDone:       {"Done"},
	tui.MeaningDownload:   {"Download", "Download as ZIP"},
	tui.MeaningEdit:       {"Edit", "Edit prompt", "Prompt", "Open the output in your editor", "Output in editor", "Type a path"},
	tui.MeaningExpand:     {"Expand"},
	tui.MeaningFetch:      {"Fetch"},
	tui.MeaningFilter:     {"Filter"},
	tui.MeaningFullScreen: {"Full screen", "Exit full screen", "Zoom the group", "Zoom", "Unzoom"},
	tui.MeaningHelp:       {"All keys", "Take the tour"},
	tui.MeaningHistory:    {"History", "History of this file", "Show history", "History of this branch"},
	tui.MeaningInsert:     {"Insert path", "Paste here"},
	tui.MeaningInstall:    {"Install", "Install agent"},
	tui.MeaningMenu:       {"Menu"},
	tui.MeaningMore:       {"More", "Options"},
	tui.MeaningMove: {"Move", "Move to", "Move right", "Move left", "Move up", "Move down", "Move to front", "Move to back",
		"Move the tab to the front", "Move the tab to the back"},
	tui.MeaningNew: {"New", "New file", "New folder", "New space", "New space here", "New tab", "New agent", "New branch",
		"New worktree", "Add folder", "Add machine", "Connect to Crew", "Connect repository", "Add repository"},
	tui.MeaningNext:         {"Next change"},
	tui.MeaningOpenExternal: {"Open entry"},
	tui.MeaningPack:         {"Pack"},
	tui.MeaningParent:       {"Parent folder", "Up", "Folder above"},
	tui.MeaningPin:          {"Pin to top", "Unpin"},
	tui.MeaningPreview:      {"Preview in browser", "Safe preview"},
	tui.MeaningPull:         {"Pull"},
	tui.MeaningPush:         {"Push"},
	tui.MeaningRedo:         {"Redo"},
	tui.MeaningRefresh:      {"Refresh", "Sync now", "Reconnect", "Read the settings file again", "Another", "Try again", "Load again"},
	tui.MeaningRename: {"Rename", "Rename the pane", "Rename the tab", "Rename the space", "Rename pane", "Rename tab",
		"Rename space"},
	tui.MeaningResize: {"Resize the group", "Resize the group to the left", "Resize the group downwards", "Resize the group upwards",
		"Resize the group to the right", "Resize mode", "Resize left", "Resize down", "Resize up", "Resize right"},
	tui.MeaningRestart:        {"Restart"},
	tui.MeaningSearch:         {"Search", "Find", "Find name", "Find text", "New search"},
	tui.MeaningSelect:         {"Select", "Mark line"},
	tui.MeaningSend:           {"Send", "Send to"},
	tui.MeaningSidebar:        {"Collapse or expand the sidebar", "Sidebar left"},
	tui.MeaningSidebarBottom:  {"Sidebar bottom"},
	tui.MeaningSidebarRight:   {"Sidebar right"},
	tui.MeaningSidebarTop:     {"Sidebar top"},
	tui.MeaningSignIn:         {"Sign in"},
	tui.MeaningSort:           {"Sort"},
	tui.MeaningSortAscending:  {"Ascending"},
	tui.MeaningSortDescending: {"Descending"},
	tui.MeaningSplit:          {"Split", "Split right", "Split left"},
	tui.MeaningSplitRows:      {"Split up", "Split down"},
	tui.MeaningStage:          {"Stage", "Stage file", "Stage all"},
	tui.MeaningStagePart:      {"Stage line", "Stage lines", "Stage marked lines", "Stage hunk"},
	tui.MeaningStash:          {"Stashes", "Stash changes", "With new files", "Stash changes and new files"},
	tui.MeaningStashPop:       {"Pop"},
	tui.MeaningStop:           {"Stop", "Stop preview", "End", "End all"},
	tui.MeaningSudo:           {"Use sudo"},
	tui.MeaningSudoEnd:        {"End sudo"},
	tui.MeaningSwitch:         {"Switch", "Switch to this branch"},
	tui.MeaningTop:            {"Top folder"},
	tui.MeaningUndo:           {"Undo"},
	tui.MeaningUnpack:         {"Unpack"},
	tui.MeaningUnstage:        {"Unstage", "Unstage file", "Unstage all"},
	tui.MeaningUnstagePart:    {"Unstage line", "Unstage lines", "Unstage marked lines", "Unstage hunk"},
	tui.MeaningUpdate:         {"Update", "Update connection", "Update qcrew"},
	tui.MeaningUpload:         {"Upload", "Upload folder", "Upload here", "Upload folder here"},
}

// ownLabels are the labels of actionIcons that mean nothing the table of the kit has, though the words of some are
// close to one of it.
var ownLabels = []string{
	"Large files", "Limits", "Reset", "Allow this size", "Cut", "Two panes", "One pane", "Other pane",
	"Show in its folder",
	"Generate", "Generate a password or key", "Fill values", "Disk usage", "Permissions", "Trash", "Restore", "Empty",
	"Source", "Formatted", "Blame", "Hide blame", "Newer version", "Add to favorites", "Remove from favorites",
	"Previous folder", "Next folder",
	"Compare", "Compare with now", "Compare with another", "Swap sides", "Full difference", "Since common base",
	"Spaces", "Agents", "Session", "Leftover processes", "What's new", "Detach, programs go on",
	"Folders first", "Hidden", "git", "All files", "Current branch", "Cards", "Table", "Side by side", "Below each other",
	"Compare with", "Collapse or expand the second sidebar", "Open as space", "Open beside", "Open a worktree", "Full width", "Show both lists", "Show as tabs", "Even out the row",
	"Give access", "Show deploy key", "Save as snippet", "Put in a terminal", "Type in the agent", "Send right-clicks to pane", "Use qcrew right-click menu",
	"Layout", "Line", "Below", "Sidebar", "Free", "Large",
	"Focus the group on the left", "Focus the group below", "Focus the group above", "Focus the group on the right",
	"Focus the next group", "Focus the previous group", "Focus the last used group",
	"Focus left", "Focus down", "Focus up", "Focus right",
	"Swap with the group on the left", "Swap with the group below", "Swap with the group above", "Swap with the group on the right",
	"Swap left", "Swap down", "Swap up", "Swap right",
	"Next tab", "Previous tab", "Tab by number", "Next space", "Previous space", "Space by number", "Next agent", "Previous agent",
	"Agent by number", "Next group", "Previous group", "Last group", "Next area", "Navigate spaces and groups", "Navigate mode",
	"Go to a space or pane", "Go to the pane of the notification", "Go to agent", "Choose a space",
}

// deviations are the icons qcrew chose against the table.
func deviations() []tuitest.IconDeviation {
	out := []tuitest.IconDeviation{
		{Name: "Restart", Icon: IconRefresh, Reason: "two arrows read as exchanging, and stand for Switch, Swap and Transfers here"},
		{Name: "End all", Icon: icons.CircleCross, Reason: "tells it from End beside it"},
		{Name: "New worktree", Icon: IconGit, Reason: "tells it from New space and New agent beside it"},
		{Name: "Back to space", Icon: icons.Stack, Reason: "it names the place it leads to"},
		{Name: "Safe preview", Icon: icons.Shield, Reason: "tells it from Preview in browser beside it"},
		{Name: "Check server key", Icon: icons.Shield, Reason: "it is about trust in the server, not a check of what is there"},
	}
	for icon, labels := range map[tui.IconName][]string{
		IconMove: {"Move", "Move to", "Move right", "Move to back", "Move the tab to the back"},
		IconLeft: {"Move left", "Move to front", "Move the tab to the front"},
		IconUp:   {"Move up"},
		IconDown: {"Move down"},
	} {
		for _, label := range labels {
			out = append(out, tuitest.IconDeviation{Name: label, Icon: icon, Reason: "the arrow points where it moves"})
		}
	}
	return out
}

func TestActionsHaveTheIconOfTheKit(t *testing.T) {
	app := tuitest.IconApp{Deviations: deviations()}
	known := slices.Clone(ownLabels)
	for _, meaning := range slices.Sorted(maps.Keys(meanings)) {
		for _, label := range meanings[meaning] {
			app.Places = append(app.Places, tuitest.IconPlace{Name: label, Meaning: meaning, Icon: actionIcons[label]})
			known = append(known, label)
		}
	}
	tuitest.CheckIcons(t, app)
	for _, label := range slices.Sorted(maps.Keys(actionIcons)) {
		if !slices.Contains(known, label) {
			t.Errorf("%q is neither in meanings nor in ownLabels", label)
		}
	}
	slices.Sort(known)
	for i, label := range known {
		if actionIcons[label] == "" || i > 0 && known[i-1] == label {
			t.Errorf("%q has no icon or is listed twice", label)
		}
	}
}
