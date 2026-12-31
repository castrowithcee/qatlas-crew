package ui

import (
	"slices"
	"strings"
)

// copyHelps are the keys of copy mode, see copyMotions and copyAction.
var copyHelps = []struct {
	text string
	keys []string
}{
	{"Move", []string{"h", "j", "k", "l", "←", "↓", "↑", "→"}},
	{"Next word, word before, end of word", []string{"w", "b", "e"}},
	{"The same, up to a blank", []string{"W", "B", "E"}},
	{"Start and end of the line", []string{"0", "$", "home", "end"}},
	{"First sign of the line", []string{"^"}},
	{"Paragraph up and down", []string{"{", "}"}},
	{"Top and bottom", []string{"g", "G"}},
	{"Page up and down", []string{"pgup", "pgdown", "ctrl+b", "ctrl+f"}},
	{"Half a page up and down", []string{"ctrl+u", "ctrl+d"}},
	{"Select, select lines", []string{"v", "space", "V"}},
	{"Copy and leave", []string{"y", "enter"}},
	{"Search down and up", []string{"/", "?"}},
	{"Next and previous match", []string{"n", "N"}},
	{"Drop selection and search, or leave", []string{"esc"}},
	{"Leave", []string{"q"}},
}

// copyKeys leaves out what opens the list of actions, which goes before copy mode.
func (m *Model) copyKeys() []keyHelp {
	var out []keyHelp
	for _, h := range copyHelps {
		keys := slices.DeleteFunc(slices.Clone(h.keys), m.isActionsKey)
		if len(keys) > 0 {
			out = append(out, keyHelp{inCopy, h.text, strings.Join(keys, " ")})
		}
	}
	return out
}

var resizeHelps = []keyHelp{
	{inResize, "Move a border", "h j k l, ← ↓ ↑ →"},
	{inResize, "Leave", "esc enter"},
}

// navigateKeys are the keys of navigate mode: those of the settings and those with a fixed meaning.
func (m *Model) navigateKeys() []keyHelp {
	keys := m.keymap()
	var out []keyHelp
	add := func(text, names string) {
		if names != "" {
			out = append(out, keyHelp{inNavigate, text, names})
		}
	}
	for _, row := range []struct{ action, text, fixed string }{
		{"navigate_workspace_up", "Mark the space above", ""},
		{"navigate_workspace_down", "Mark the space below", ""},
		{"navigate_pane_left", "Group on the left", "←"},
		{"navigate_pane_down", "Group below", ""},
		{"navigate_pane_up", "Group above", ""},
		{"navigate_pane_right", "Group on the right", "→"},
	} {
		names := keyNames(keys, row.action)
		if row.fixed != "" {
			names = strings.TrimPrefix(names+", "+row.fixed, ", ")
		}
		add(row.text, names)
	}
	add("Open the marked space", "enter")
	add("Open a space by number", "1 to 9")
	add("Next and previous group", "tab, shift+tab")
	_, prefixed := keys.Prefixed("space")
	if _, bound := keys.InNavigate("space"); !bound && !prefixed && m.grouped() {
		add("Open and close a machine", "space")
	}
	add("Leave", "esc")
	return out
}

// fixedHelps are the keys of editors, areas and the mouse, which the settings do not change.
var fixedHelps = []keyHelp{
	{inEditors, "Save, commit, apply a prompt", "ctrl+s"},
	{inEditors, "Commit, send a prompt", "ctrl+enter"},
	{inEditors, "Copy, cut, paste", "ctrl+c ctrl+x ctrl+v"},
	{inEditors, "Undo, redo", "ctrl+z ctrl+y"},
	{inEditors, "Select all", "ctrl+a"},
	{inEditors, "Find", "ctrl+f"},
	{inEditors, "Next and previous match", "alt+g alt+u"},
	{inEditors, "Match case, pattern, in selection", "alt+t alt+e alt+v"},
	{inEditors, "Replace, replace all", "alt+x alt+y"},
	{inEditors, "Wrap lines, line numbers", "alt+w alt+r"},
	{inEditors, "Copy, select all, find, undo, too", "alt+c alt+a alt+s alt+z"},
	{inEditors, "Indent and outdent a list", "tab shift+tab"},
	{inEditors, "Compare, overwrite, reload a file", "ctrl+t ctrl+o ctrl+r"},
	{inEditors, "Create a deleted file again", "ctrl+n"},
	{inEditors, "Discard a deleted file or a message", "ctrl+d"},
	{inEditors, "Cancel", "esc"},

	{inFields, "Copy, undo and select as in editors", "ctrl+a c x v z y"},
	{inFields, "Select", "shift and the arrows"},
	{inFields, "Start, end", "home ctrl+e"},
	{inFields, "A word back, forth", "alt+b alt+f"},
	{inFields, "Delete up to the cursor, from it", "ctrl+u ctrl+k"},
	{inFields, "Delete the word before, after", "ctrl+w alt+d"},

	{inLists, "Move", "↑ ↓ pgup pgdown home end"},
	{inLists, "Move, in Git and Overview", "k j"},
	{inLists, "Move, while you search in a window", "ctrl+p ctrl+n"},
	{inLists, "Open", "enter"},
	{inLists, "Run a snippet", "ctrl+enter"},
	{inLists, "Actions of the entry", "m"},
	{inLists, "List of actions", ":"},
	{inLists, "Find", "ctrl+f"},
	{inLists, "Back", "esc"},

	{inFiles, "New file, new folder", "n N"},
	{inFiles, "Edit", "e"},
	{inFiles, "Rename", "f2 r"},
	{inFiles, "Delete", "delete d"},
	{inFiles, "Select several, start or end it", "space x"},
	{inFiles, "Cut, to move within the machine", "ctrl+x"},
	{inFiles, "Copy, paste on any machine", "ctrl+c ctrl+v"},
	{inFiles, "Undo the last change", "ctrl+z"},
	{inFiles, "Move to the shown folder", "h"},
	{inFiles, "Filter, find text in all files", "/ f"},
	{inFiles, "Copy, insert the path of a file", "c i"},
	{inFiles, "Next and previous match in a file", "] ["},
	{inFiles, "Wrap lines, line numbers", "w #"},
	{inFiles, "Parent, top folder, back to the space", "u t b"},
	{inFiles, "Sort, reverse, folders first", "s S o"},
	{inFiles, "Hidden entries, columns", ". v"},
	{inFiles, "Switch a column", "space"},
	{inFiles, "Stop a search", "x"},
	{inFiles, "Type a path, in the Files window", "ctrl+l"},
	{inFiles, "Complete a typed path", "tab"},
	{inFiles, "Other pane of the Files window", otherPaneKey},
	{inFiles, "Back, forward, up", "alt+← alt+→ alt+↑"},

	{inGit, "Stage or unstage a file or line", "space"},
	{inGit, "Stage lines, a block", "s S"},
	{inGit, "Stage all, unstage all", "a u"},
	{inGit, "Discard, drop a stash", "d delete"},
	{inGit, "Commit, amend", "c C"},
	{inGit, "Next and previous change", "n p"},
	{inGit, "Side by side", "v"},
	{inGit, "Move a diff sideways", "← →"},
	{inGit, "Back, in a diff or history", "backspace"},
	{inGit, "Switch, new branch, fetch", "s n f"},
	{inGit, "Pull, push", "p P"},
	{inGit, "Current branch in the history", "b"},
	{inGit, "Stash, with new files", "z Z"},
	{inGit, "Apply a stash, pop it", "a p"},

	{inOverview, "Choose a repository", "← →"},
	{inOverview, "Git, files, open as space, copy path", "g f o y"},
	{inOverview, "Filter", "/"},
	{inOverview, "Refresh, change the view", "r v"},
	{inOverview, "Sort, filter by state, clear", "s c x"},

	{byMouse, "Mark", "click"},
	{byMouse, "Open", "double click"},
	{byMouse, "Menu", "right click, long press"},
	{byMouse, "Select several files", "ctrl+click"},
	{byMouse, "Open a web link in a pane", "ctrl+click"},
	{byMouse, "Select text, order spaces, resize", "drag"},
}
