package ui

import (
	"cmp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// buttonTips say what the buttons of windows and of the prompt editor do, by their labels.
var buttonTips = map[string]string{
	"Show me around": "A short tour of the places on the screen",
	"Add machine":    "Save another machine to work on", "Cancel": "Close without doing it",
	"Close": "Close this window", "Connect": "Save the machine and connect to it",
	"Copy": "Copy the files here", "Copy address": "Copy the address of the preview",
	"Copy all": "Copy the whole text", "Copy line": "Copy the line that leads to the preview",
	"Undo": "Take back the last change", "Redo": "Do the change again", "Search": "Find in the text",
	"Copy text":   "Copy the texts of the prompts",
	"Copy report": "Copy what the checks found", "Create": "Create it", newAgentTitle: "Choose an agent and start it instead", "Delete": "Delete it for good",
	"Discard": "Throw your changes away", "Download": "Download it now", "Edit": "Change the marked snippet", "Fix": "Repair what the checks found",
	"Go on": "Continue", "Insert": "Put it into the focused pane", "Keep both": "Copy under another name",
	"Keep editing": "Go back to your text", "Keep it": "Join the server that is there",
	"Layout": "Choose where the editor sits",
	"Later":  "Ask again later", "Apply": "Write the text into the input of the agent",
	"More": "Further actions for this entry", "New": "Write a new snippet", "Not now": "Leave it as it is",
	"Open tab": "Open a tab where you can sign in", "Other file": "Read another ssh config file",
	"Paste": "Paste the text at the cursor of the program", "Remove": "Remove it", "Replace": "Overwrite what is there",
	"Cancel clone": "Stop cloning and remove what is there", "Clone": "Clone it and open it as a space",
	"Clone repository": "Clone a repository and open it as a space", "Open terminal": "Set up the Git login there",
	"Restart": "Restart and end the programs", "Run": "Put it in and run it", "Save": "Keep what you entered",
	"Save anyway": "Keep it despite the warning", "Send": "Write the text and send it to the agent",
	"Connect agents": "Choose which agents report to Crew", "Settings": "Open the settings",
	"Show in folder": "Show what arrived in Files", "Sign in": "Give this machine your password or key",
	"Skip": "Leave this file out", "Start": "Close the welcome and begin", "Stop": "End the copying",
	"Stop session": "End the session with its programs", "Switch session": "Leave and open the other one",
	"Stop preview": "End the preview in the browser", "Switch off": "Disconnect and keep the machine",
	"Try again": "Do it once more", "Update": "Get the newest version", "Update now": "Get the newest version now",
	"Use ~/.ssh/config": "Read your own ssh config", "Write text": "Write the text into the field",
	"Install": "Set this up", "Upload": "Upload what is marked",
	"Download here": "Download into the shown folder",
	"Pack":          "Pack into one archive",
	"Detach":        "Leave this window, the programs go on", "Switch": "Go to the other machine", "OK": "Do it",
	"Stash": "Put the changes aside", "Restore": "Go on with the text that was not saved", "Rename": "Give it this name",
	"Open again": "Bring the tab back with your changes", "Leave Crew": "Close this window of Crew",
	"Overwrite": "Replace the file with your text", "Load file": "Replace your text with the file",
	"Compare": "Show your text beside the file", "Create again": "Write the file anew with your text",
	"Edit here": "Use the editor of Crew", "Drop": "Throw the stash away", "Amend": "Change the last commit",
	integrationConnect: "Let it report its conversation to Crew", integrationUpdate: "Bring what reports to Crew up to date",
	integrationDisconnect: "Stop it reporting to Crew, the agent stays",
	installAgent:          "Show the command that installs it, nothing runs without a yes",
	sentinelSwitchOn:      "Check what agents are about to run",
	sentinelRenew:         "Put the hook of Sentinel back",
	sentinelSwitchOff:     "Run without the check again",
	setUpLabel:            "Install the qcrew for its system there",
	"After the prefix":    "Record a key that follows the prefix", "On its own": "Record a key that acts at once",
	"Use this key": "Write it to the settings file", "Another key": "Record again",
	"Move here": "Take it from what has it now", "Move and reset": "Take the default key back",
	"Reset all": "Give every key its default",
	updateThere: "Bring that machine up to date", updateHere: "Bring this qcrew up to date",
	restartThere: "Restart the server on that machine", openDoctor: "Check and repair the setup here",
}

// sourceTips say what the buttons of the snippet sources do, by the ID the panel gives them up to its colon.
var sourceTips = map[string]string{
	"connect": "Connect a private repository for your snippets", "add": "Add a repository to read snippets from",
	"sync:": "Transfer to and from the repository now", "disconnect:": "Stop transferring, the snippets stay",
	"remove:": "Remove this source", "switch:": "Show the snippets of this source, or not",
	"access:": "Give a token or a deploy key", "key:": "Show the deploy key of this source",
	"hostkey:": "Look at the key of the server", "token": "Store a token for the server",
	"token:": "Delete the token from this device", "deploykey": "Make a key for this repository alone",
	"copy": "Copy the public key", "trust": "Accept the key of this server", "retry": "Do it once more",
	"reload": "Read the sources again", "giveup": "Forget this connection", "later": "Leave this for now",
	"cancel": "Close without doing it", "cancel:": "Stop what is running",
}

// sourceTip is the tooltip of an item of the panel of the snippet sources, "" for what is none of its buttons.
func sourceTip(item string) string {
	id, ok := strings.CutPrefix(item, "\x00M")
	if i := strings.IndexByte(id, ':'); i >= 0 {
		id = id[:i+1]
	}
	if !ok {
		return ""
	}
	return sourceTips[id]
}

// layoutTips say where a button of the prompt editor puts it.
var layoutTips = map[string]string{
	"line": "A line below the terminal", "below": "Below the terminal",
	"sidebar": "A view beside Files and Git",
	"free":    "A window you move and size", "large": "Over the whole screen",
}

// tipped is the target of b with its tooltip.
func (b windowButton) tipped() target {
	t := b.target
	t.name = strings.TrimRight(b.label, " 0123456789")
	t.tip = cmp.Or(t.tip, buttonTips[t.name]) // a label can count
	if t.name == "Cancel" {
		t.tipKey = cmp.Or(t.tipKey, "esc")
	}
	if t.tip == "" && look.Untold != nil {
		look.Untold(b.label)
	}
	return t
}

// controlTip is the tooltip of control i of the settings page, and its name where it is a button with a label.
func (l settingsLayout) controlTip(i int) (name, tip string) {
	for _, it := range l.items {
		if i >= len(it.controls) {
			i -= len(it.controls)
			continue
		}
		c, about := it.controls[i], cmp.Or(it.label, it.hint)
		if c.tip != "" {
			return c.label, c.tip
		}
		switch c.kind {
		case switchControl:
			return "", "Switch " + about + " on or off"
		case listControl:
			return "", "Choose " + about
		case valueControl:
			return "", "Change " + about
		}
		text := cmp.Or(buttonTips[c.label], c.label)
		if about != "" {
			text += ": " + about
		}
		return c.label, text
	}
	return "", ""
}

// surfaceTip is the tooltip of a surface of the frame or of a window, all "" for what is no button and has no name cut
// short. name is that of a button.
func (m *Model) surfaceTip(id string, t target, r Rect) (name, text, key string) {
	switch {
	case t.tip != "":
		return t.name, t.tip, t.tipKey
	case id == "popupclose" || id == "pickclose":
		return "Close", "Close this window", "esc"
	case id == "pickmachine":
		return "", "Choose the machine of the folder", ""
	}
	switch t.kind {
	case onButton:
		label, sentence, key := m.actionTip(t.action)
		return cmp.Or(t.name, label), sentence, key
	case onArea, onView, onViewClose:
		return m.viewTip(t)
	case onTab, onSpace, onAgent:
		return "", m.fullName(t, r), ""
	case onStatus:
		return m.statusTip(t.action)
	}
	if t.kind == onMode && t.action == actSpaceList {
		return "", "Pick a space from the list", ""
	}
	if v, ok := m.viewOf(t.machine); t.kind == onHost && ok && v.State == machines.LoginNeeded {
		return "", "", "" // a click signs in
	}
	at := frameTips[t.kind]
	return cmp.Or(t.name, m.toggleName(t.kind), at.name), at.sentence, m.tipKey(t.kind, at.action)
}

// toggleName is what the button of the hidden sidebar brings back, "" for every other one.
func (m *Model) toggleName(kind targetKind) string {
	if kind == onSideToggle && m.side.Hidden {
		return "Sidebar"
	}
	return ""
}

// viewTip is that of the buttons and tabs of the views.
func (m *Model) viewTip(t target) (name, text, key string) {
	title := kindTitle(state.Kind(t.action))
	if t.kind == onViewClose {
		return "Close", "Close " + title, ""
	}
	return title, areaTips[title], ""
}

// frameTips are the names and sentences of the buttons of the frame and the actions whose keys do the same. Without a
// name it is a heading or what says something, not a button.
var frameTips = map[targetKind]struct{ name, sentence, action string }{
	onFiles:       {"Files", "All files on all machines, apart from any space", actAllFiles},
	onFilesClose:  {"Close", "Close this tab", actCloseTab},
	onFilesNew:    {"New tab", "Another tab with this folder", actNewTab},
	onFilesStep:   {"", "Go to the tab beside this one", ""},
	onFilesPlaces: {"Places", "Machines, places and recent folders", ""},
	onRetry:       {"", "Start the program again", ""},
	onClose:       {"Close", "Close this tab", "close_tab"},
	onNewTab:      {"New tab", "New tab, a terminal. A right-click has agents too", actNewTab},
	onPrev:        {"Earlier tabs", "Show the tabs before", ""},
	onNext:        {"Later tabs", "Show the tabs after", ""},
	onSplitButton: {"Split", "A new terminal left, right, above or below", ""},
	onEditPrompt:  {"Edit prompt", "Write the input of this agent in an editor of its own", ""},
	onFull:        {fullLabel, "Only the terminals and the status line", "fullscreen"},
	onUnfull:      {"Exit full screen", "Exit full screen", "fullscreen"},
	onNotice:      {"", "Close this notice", ""},
	onToast:       {"", "Go to the pane of the notification", "open_notification_target"},
	onSideToggle:  {"Collapse", "Collapse or expand the sidebar", "toggle_sidebar"},
	onDockFold:    {"Collapse", "Overview, Files and Git stay open and come back with one click", "toggle_second_sidebar"},
	onNewSpace:    {newSpaceLabel, "Open a folder on this or another machine", "new_workspace"},
	onSort:        {"", "Order the agents by space or by urgency", ""},
	onSpacesTab:   {"Spaces", "List the spaces", ""},
	onAgentsTab:   {"Agents", "List the agents of all spaces", ""},
	onMenu:        {"Menu", "Settings, keys, snippets and everything about Crew", ""},
	onHost:        {"", "Fold or unfold the spaces of this machine", ""},
	onPinned:      {"", "Fold or unfold the pinned spaces", ""},
	onGroups:      {"", "Fold or unfold the worktrees", ""},
	onFloatClose:  {"Close", "Close this popup", ""},
	onMode:        {"Leave mode", "Leave this mode", ""},
}

func (m *Model) tipKey(kind targetKind, action string) string {
	switch {
	case kind == onEditPrompt:
		return m.promptKey()
	case kind == onMode:
		return "esc"
	case action == "":
		return ""
	}
	return m.boundKey(action, 0)
}

// actionTip is the tooltip of a button that runs the action of that name, and what that action is called.
func (m *Model) actionTip(name string) (label, sentence, key string) {
	i := slices.IndexFunc(config.Actions, func(a config.Action) bool { return a.Name == name })
	if i < 0 {
		return "", "", ""
	}
	a := config.Actions[i]
	return a.Help, a.Desc, m.boundKey(name, 0)
}

// areaTips say what the buttons of the areas show.
var areaTips = map[string]string{
	"Overview": "How the repositories of this space stand",
	"Files":    "Browse and edit the files of this space",
	"Git":      "Changes, commits and branches",
	"Prompt":   "Write the input of the agent in the active tab",
}

func (m *Model) statusTip(action string) (name, text, key string) {
	switch action {
	case statusSync:
		return "Snippets", "Snippets. " + m.syncText() + " Click for the settings", ""
	case statusSnippets:
		return "Snippets", "Open your snippets", ""
	case statusKeys: // the button "Actions" of the menu row
		if keys := m.actionsKeys(); len(keys) > 0 {
			key = keys[0]
		}
		return "Actions", "Find everything you can do", key
	case statusMouse:
		return "Mouse", m.mouseTip(), ""
	case statusRepo:
		return "", "Open Git for this folder", ""
	case statusFolder:
		return "", "Show the repositories of this folder", ""
	case statusPrompt:
		return frameTips[onEditPrompt].name, frameTips[onEditPrompt].sentence, m.promptKey()
	case statusUpdate:
		return "Update", "Get the newest version", m.boundKey("update", 0)
	case statusClone:
		return m.cloneLabel(), "Repositories being cloned", m.boundKey("clones", 0)
	case statusPreview:
		return "Preview", m.previewTip(), ""
	case statusLargeFiles:
		return largeName, m.largeTip(), ""
	case statusTransfers:
		return m.transfers.label, "Files being copied between folders and machines", m.boundKey("transfers", 0)
	}
	return "", "", ""
}

// fullName is the name of a tab, space or agent whose row cuts it short, and always the path of a file.
func (m *Model) fullName(t target, r Rect) string {
	var name string
	var beside int // what the row draws besides the name
	switch t.kind {
	case onTab:
		sp, tab := m.tab(t.id)
		if tab == nil {
			return ""
		}
		if tab.Kind == state.KindFile {
			return clean(tab.Content().File(), false)
		}
		name, beside = m.tabName(m.client.Client, sp, tab), tabExtra+m.method.StringWidth(m.tabIcon(tab)+m.statusSign(tab))
	case onSpace:
		name, beside = m.spaceName(t)
	case onAgent:
		name, beside = m.agentName(t), 3
	}
	// The strip shows one letter.
	if m.side.Hidden && t.kind != onTab || m.method.StringWidth(name)+beside > r.Width {
		return name
	}
	return ""
}

// spaceName is the name of a space or worktree and the cells of its row that are not for it.
func (m *Model) spaceName(t target) (name string, beside int) {
	entries, list := m.spaceList(m.side.parts(m.layout().side))
	list.each(func(i int, _ Rect) {
		e := entries[i]
		switch {
		case e.space == nil || e.view.ID != t.machine || e.id() != t.id:
		case e.group != nil:
			name, beside = clean(e.group.Name, false), 9 // with the branch of the tree
		case e.space.Pinned && len(e.space.Groups) > 0:
			name, beside = clean(e.space.Name, false), 7 // with the pin and the fold
		case e.space.Pinned:
			name, beside = clean(e.space.Name, false), 5
		default:
			name, beside = clean(e.space.Name, false), 4 // the margins, the status and its blank
		}
	})
	return name, beside
}

func (m *Model) agentName(t target) string {
	entries, _ := m.agentList(m.side.parts(m.layout().side))
	i := slices.IndexFunc(entries, func(e agentEntry) bool { return e.view.ID == t.machine && e.info.ID == state.ID(t.id) })
	if i < 0 {
		return ""
	}
	var parts []string
	for _, s := range m.agentPlace(entries[i], 1<<16, entryName(false)) {
		parts = append(parts, s.text)
	}
	return strings.TrimSpace(strings.Join(parts, ""))
}

// promptTip is the close sign or a button of the prompt editor at x, y. The targets of its editor explain
// themselves.
func promptTip(w *promptWindow, x, y int) (tui.Target, string, bool) {
	if w.closeSign.contains(x, y) {
		return tui.Target{Rect: tui.Rect(w.closeSign), Zone: tui.ZoneRows, Item: "close",
			Tip: "Close and keep the input as it was", TipKey: "esc"}, "Close", true
	}
	t, ok := TargetAt(w.targets, x, y)
	id, button := look.Clicked(tui.MouseResult{Item: t.Item})
	if !ok || !button {
		return t, "", ok
	}
	if way, moves := strings.CutPrefix(id, promptMove); moves {
		t.Tip = layoutTips[way]
		return t, layoutName(way), true
	}
	label, key := w.buttonKey(id)
	t.Tip, t.TipKey = buttonTips[label], key
	return t, label, true
}

// layoutName is what the button of a layout says.
func layoutName(way string) string {
	for _, c := range promptLayouts() {
		if c.value == way {
			return strings.ToUpper(c.label[:1]) + c.label[1:]
		}
	}
	return ""
}

// buttonKey is the label of the button of that ID in the window and the key that does the same.
func (w *promptWindow) buttonKey(id string) (label, key string) {
	switch id {
	case promptUndo:
		label, key = "Undo", "ctrl+z"
	case promptRedo:
		label, key = "Redo", "ctrl+y"
	case promptSearch:
		label, key = "Search", "ctrl+f"
	case promptCopy:
		label = "Copy all"
	case promptCancel:
		label, key = "Cancel", "esc"
		if w.inLine {
			label = "Close"
		}
	case promptLayoutList:
		label = "Layout"
	case promptApply:
		label, key = "Apply", "ctrl+s"
		if w.insert {
			label = "Paste"
		}
	case promptSend:
		label, key = "Send", "ctrl+enter"
	}
	return label, key
}
