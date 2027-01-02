package look

import (
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

// actionIcons is the one table of which icon stands for which action, by its label. Every bar, the list of actions and
// the menus read it, so that an action has the same icon everywhere. An action with a longer name there has both.
var actionIcons = map[string]tui.IconName{
	// the tab row
	"Overview": IconOverview, "Files": IconFiles, "Git": IconGit, "Edit prompt": IconPrompt, "Prompt": IconPrompt, "Split": IconSplit,
	"Two panes": IconSplit, "One pane": IconLarge, "Other pane": icons.Location,
	"Terminal": IconTerminal, "Full screen": IconZoom, "Exit full screen": IconZoom, "Actions": IconActions,
	"Split right": IconSplit, "Split left": IconSplit, "Split up": IconStack, "Split down": IconStack,
	// the sidebar
	"Menu": IconMenu, "New space": icons.Plus, "Spaces": icons.Stack, "Agents": IconAgent,
	"Sort": icons.SortDescending, "Settings": icons.Settings, "New tab": icons.Plus, "New agent": icons.Plus, "New worktree": IconGit,
	// secrets
	"Generate": icons.Wand, "Generate a password or key": icons.Wand, "Fill values": icons.Sparkles, "Another": IconRefresh,
	"Clone repository": icons.Files, "Clones": icons.Files,
	// files
	"New": icons.Plus, "New file": icons.Plus, "New folder": icons.Plus, "Edit": icons.Edit, "Rename": icons.Pencil,
	"Find": icons.Search, "Show in its folder": icons.ExternalLink, "Find name": icons.Search, "Find text": icons.Search, "New search": icons.Search,
	"Stop": icons.Stop, "Select": IconSelect, "Done": icons.Check, "Move": IconMove,
	"Upload": icons.FileUpload, "Upload folder": icons.FileUpload, "Download": icons.Download,
	"Pack": icons.Archive, "Unpack": icons.Package, "Download as ZIP": icons.Download, "Send to": icons.Send,
	"Copy": icons.Copy, "Cut": IconMove, "Copy path": icons.Copy, "Copy paths": icons.Copy, "Insert path": IconInsert,
	"Paste here": IconInsert, "Delete": icons.Trash,
	"Add to favorites": icons.Star, "Remove from favorites": icons.Star, "Trash": icons.Trash, "Restore": IconUndo, "Delete for good": icons.Trash,
	"Empty": icons.CircleCross, "More": IconMore, "Back to space": icons.Stack,
	"Disk usage": icons.ChartPie, "Permissions": icons.Lock, "Up": IconUp, "Back": icons.SkipBack,
	"Previous folder": IconLeft, "Next folder": IconMove, "Folder above": IconUp, "Type a path": icons.Edit,
	"Source": icons.Code, "Formatted": icons.FileText, "Blame": icons.User, "Hide blame": icons.User, "Newer version": IconUndo,
	"Use sudo": icons.Key, "End sudo": icons.CircleCross, "Preview in browser": icons.Globe, "Safe preview": icons.Shield, "Stop preview": icons.Stop,
	// the options below the list of files
	"Ascending": IconUp, "Descending": IconDown, "Folders first": IconFiles, "Hidden": icons.Eye,
	"git":     IconGit, // of ".git", as ActionIcon drops the dot
	"Columns": icons.Table, "Try again": IconRefresh, "Load again": IconRefresh,
	// git
	"Stage": icons.Plus, "Stage file": icons.Plus, "Unstage": IconUndo, "Unstage file": IconUndo,
	"Stage line": icons.CirclePlus, "Stage lines": icons.CirclePlus, "Stage marked lines": icons.CirclePlus,
	"Unstage line": icons.CircleMinus, "Unstage lines": icons.CircleMinus, "Unstage marked lines": icons.CircleMinus,
	"Commit": icons.Check, "Discard": icons.Trash, "Discard changes": icons.Trash, "Discard message": icons.Trash,
	"Push": IconUp, "Pull": IconDown, "Side by side": IconSplit, "Below each other": IconStack,
	"Branches": IconGit, "History": icons.Clock, "History of this file": icons.Clock, "Stashes": icons.Archive,
	"All files": icons.Files, "Current branch": IconGit, "Next change": icons.SkipForward, "Copy hash": icons.Copy,
	"Show history": icons.Clock, "History of this branch": icons.Clock,
	"Switch": icons.Exchange, "Switch to this branch": icons.Exchange, "New branch": icons.Plus, "Fetch": icons.CloudConnection,
	"Stash changes": icons.Archive, "With new files": icons.Archive, "Stash changes and new files": icons.Archive,
	"Apply": icons.Check, "Apply and keep": icons.Check, "Pop": icons.FileUpload, "Drop": icons.Trash,
	// overview
	"Cards": IconOverview, "Table": icons.Table, "Refresh": IconRefresh, "Clear filter": IconClear,
	"Open as space": icons.Stack,
	"Limits":        icons.Settings, "Reset": IconUndo, "Add folder": icons.Plus, "Allow this size": icons.Check,
	"Large files": icons.Warning, "Copy list": icons.Copy, "Copy this line": icons.Copy,
	// settings
	"Add machine": icons.Plus, "Sign in": icons.Key, "Install": icons.Download, "Update": icons.Sparkles,
	"Install agent":   icons.Download,
	"Remove":          icons.Trash,
	"Connect to Crew": icons.Plus, "Update connection": icons.Sparkles, "Disconnect": icons.Cross,
	"Connect repository": icons.Plus, "Add repository": icons.Plus, "Sync now": IconRefresh,
	"Give access": icons.Key, "Show deploy key": icons.Key, "Check server key": icons.Shield,
	// the prompt editor
	"Undo": IconUndo, "Redo": IconRedo, "Search": icons.Search, "Copy all": icons.Copy, "Copy report": icons.Copy,
	"Type in the agent": IconAgent, "Layout": IconFree, "Send": icons.Send, "Close": icons.Cross,
	"Line": IconLine, "Below": IconBelow, "Sidebar": IconBeside, "Free": IconFree, "Large": IconLarge,
	// the other actions of the list, by their names there
	"Focus the group on the left": icons.Location, "Focus the group below": icons.Location,
	"Focus the group above": icons.Location, "Focus the group on the right": icons.Location,
	"Focus the next group": icons.Location, "Focus the previous group": icons.Location, "Focus the last used group": icons.Location,
	"Swap with the group on the left": icons.Exchange, "Swap with the group below": icons.Exchange,
	"Swap with the group above": icons.Exchange, "Swap with the group on the right": icons.Exchange,
	"Zoom the group": IconZoom, "Resize the group": IconResize, "Resize the group to the left": IconResize,
	"Resize the group downwards": IconResize, "Resize the group upwards": IconResize, "Resize the group to the right": IconResize,
	"Even out the row": IconResize,
	"Copy mode":        icons.Copy, "Open the output in your editor": icons.Edit, "Clear the screen": IconClear,
	"Rename the pane": icons.Pencil, "Rename the tab": icons.Pencil, "Rename the space": icons.Pencil,
	"Close the pane": icons.Cross, "Close the tab": icons.Cross, "Close the view": icons.Cross, "Full width": IconLarge, "With terminal": IconTerminal, "Close the space": icons.Cross,
	"Next tab": icons.Location, "Previous tab": icons.Location, "Tab by number": icons.Location,
	"Move the tab to the front": IconLeft, "Move the tab to the back": IconMove,
	"Navigate spaces and groups": icons.Location, "Navigate mode": icons.Location, "Next space": icons.Location,
	"Previous space": icons.Location, "Space by number": icons.Location, "Next agent": icons.Location,
	"Previous agent": icons.Location, "Agent by number": icons.Location, "Go to a space or pane": icons.Location,
	"Go to the pane of the notification": icons.Location, "Next area": icons.Location,
	"Open a worktree": IconGit, "Delete the worktree checkout": icons.Trash,
	"All keys": icons.Help, "Take the tour": icons.Help, "Snippets": IconSnippet, "Save as snippet": IconSnippet, "Put in a terminal": IconTerminal, "Transfers": icons.Exchange, "Doctor": icons.Tool, "Leftover processes": icons.CircleCross, "End": icons.Stop, "End all": icons.CircleCross, "Session": icons.Server, "Restart": IconRefresh,
	"Collapse or expand the sidebar":        icons.LayoutSidebar,
	"Collapse or expand the second sidebar": IconAtRight, "Read the settings file again": IconRefresh,
	"Update qcrew": icons.Sparkles, "What's new": icons.Sparkles, "Detach, programs go on": IconDetach,
	// menus
	"Close pane": icons.Cross, "Close tab": icons.Cross, "Close space": icons.Cross, "Go to agent": icons.Location, "Open beside": IconBeside,
	"Rename pane": icons.Pencil, "Rename tab": icons.Pencil, "Rename space": icons.Pencil, "Clear pane name": IconClear,
	"Pin to top": icons.Pin, "Unpin": icons.Pin, "New space here": icons.Plus, "Open entry": icons.ExternalLink,
	"Reconnect": IconRefresh, "Machines": icons.Server, "Sidebar settings": icons.Settings,
	"Collapse": IconCollapse, "Expand": IconExpand, "Show both lists": IconStack, "Show as tabs": IconSplit,
	"Options": IconMore, "Sidebar right": IconAtRight, "Sidebar left": icons.LayoutSidebar, "Sidebar top": IconAtTop,
	"Sidebar bottom": IconAtBottom,
	"Zoom":           IconZoom, "Unzoom": IconZoom, "Move to": IconMove,
	"Move right": IconMove, "Move left": IconLeft, "Move up": IconUp, "Move down": IconDown, "Last group": icons.Location,
	"Clear screen": IconClear, "Send right-clicks to pane": IconMouse, "Use qcrew right-click menu": IconMouse,
	"Output in editor": icons.Edit, "Resize mode": IconResize, "Choose a space": icons.Location,
	"Move to front": IconLeft, "Move to back": IconMove, "Next group": icons.Location, "Previous group": icons.Location,
	"Focus left": icons.Location, "Focus down": icons.Location, "Focus up": icons.Location, "Focus right": icons.Location,
	"Swap left": icons.Exchange, "Swap down": icons.Exchange, "Swap up": icons.Exchange, "Swap right": icons.Exchange,
	"Resize left": IconResize, "Resize down": IconResize, "Resize up": IconResize, "Resize right": IconResize,
	"Filter": icons.Filter, "Upload here": icons.FileUpload,
	"Upload folder here": icons.FileUpload, "Parent folder": IconUp, "Top folder": icons.Home,
	"Stage hunk": icons.CirclePlus, "Unstage hunk": icons.CircleMinus, "Stage all": icons.Plus, "Unstage all": IconUndo,
	"Amend last commit": icons.Check, "Compare with": icons.FileDiff, "Show diff": icons.FileDiff, "Diff": icons.FileDiff, "Show commit": icons.Eye, "Details": icons.Eye,
	"Compare": icons.FileDiff, "Compare with now": icons.FileDiff, "Compare with another": icons.FileDiff,
	"Swap sides": icons.Exchange, "Cancel compare": icons.Cross, "Full difference": icons.FileDiff, "Since common base": icons.FileDiff,
	"Back to the list": icons.SkipBack, "Copy name": icons.Copy, "Mark line": IconSelect,
}

// iconOnly are the actions that show their icon alone, whatever room there is.
var iconOnly = []string{"Undo", "Redo", "Search", "Line", "Below", "Sidebar", "Free", "Large"}

// ActionIcon is the icon of the action with that label, "" for none. What a label counts or chooses, a sign before it
// and the dots of one that asks more do not change it.
func ActionIcon(label string) tui.IconName {
	label = strings.TrimLeftFunc(label, func(r rune) bool { return !unicode.IsLetter(r) })
	for _, mark := range []string{" ↑", " ↓", ":"} {
		label, _, _ = strings.Cut(label, mark)
	}
	label = strings.TrimSuffix(strings.TrimSuffix(label, "..."), "…")
	return actionIcons[strings.TrimRight(label, " 0123456789")]
}

var iconNames = slices.Compact(slices.Sorted(maps.Values(allIcons())))

func allIcons() map[string]tui.IconName {
	out := maps.Clone(actionIcons)
	maps.Copy(out, fileIcons)
	out[""] = IconFile
	return out
}

// IconNames are all icons an action or a file can have.
func IconNames() []tui.IconName { return iconNames }

// Iconed gives each action without an icon that of the table, as styles draw it, and takes the name of those that show
// their icon alone.
func Iconed(styles tui.Styles, actions []Action) []Action {
	out := slices.Clone(actions)
	for i := range out {
		if name := ActionIcon(out[i].Label); out[i].Icon == "" && name != "" {
			out[i].Icon = styles.Icon(name)
		}
		if out[i].Icon != "" && slices.Contains(iconOnly, out[i].Label) {
			out[i].Label = ""
		}
	}
	return out
}

// Labeled is label with its icon before it, or the icon alone for an action that shows no name.
func Labeled(styles tui.Styles, label string) string {
	icon := styles.Icon(ActionIcon(label))
	if icon != "" && slices.Contains(iconOnly, label) {
		return icon
	}
	return strings.TrimSpace(icon + " " + label)
}
