package files

import (
	"cmp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// about says what the entries of the bar and of the menu do, by their labels, and
// names those in full whose label is too short to be found.
var about = map[string]look.Action{
	"Edit": {Key: "e", Desc: "In the editor of Crew"}, "Use sudo": {Desc: "Read it with the rights of root"}, "New": {Label: "New file", Desc: "In the marked folder"},
	"New file": {Key: "n", Desc: "In the marked folder"}, "New folder": {Key: "N", Desc: "In the marked folder"},
	"Rename": {Key: "f2", Desc: "The marked entry, or a line for each selected one"}, "Delete": {Key: "delete", Desc: "What is marked or selected"},
	"Undo": {Key: keyUndo, Desc: "Take back the last change of files"}, "Trash": {Desc: "What was deleted on this machine"},
	"Permissions": {Desc: "Who it belongs to and who may do what with it"},
	"Move":        {Desc: "To another folder"}, "Move here": {Desc: "Into the shown folder"},
	"Select": {Desc: "More than one entry"}, "Copy paths": {Desc: "Of the selected entries, one per line"},
	"Cut":  {Key: keyCut, Desc: "To move it to any folder of the machine"},
	"Copy": {Key: keyCopy, Desc: "To paste it in any folder"}, "Paste here": {Key: keyPaste, Desc: "Into the marked folder"},
	"Send to": {Desc: "Another machine"},
	"Pack":    {Desc: "Into one archive"}, "Unpack": {Desc: "Into a new folder"},
	"Download as ZIP": {Desc: "Packed on the way, nothing stays there"},
	"Upload":          {}, "Upload here": {Label: "Upload"}, "Upload folder here": {Label: "Upload folder"}, "Download": {},
	"Compare with": {Desc: "A folder or file here or on another machine"}, "Refresh": {Desc: "Read it again"},
	"Disk usage": {Desc: "What takes the room in a folder"}, "Up": {Desc: "The folder above"},
	"Copy path": {Desc: "The full path"}, "Insert path": {Desc: "Into the focused pane"},
	"Open": {Key: "enter", Desc: "The marked entry"}, "Filter": {Key: "/", Desc: "By name, in this folder"},
	"Find name": {Desc: "By name, in all folders"}, "Find text": {Key: barFindText, Desc: "In all files"},
	"New search": {Desc: "In all files"}, "Parent folder": {Key: barParent, Desc: "One folder up"},
	"Top folder": {Key: barTop, Desc: "Where the list started"}, "Back to space": {Desc: "To the folder of the space"},
	"End sudo": {Desc: "Forget the password"}, "Generate": {Desc: "A password, key or token at the cursor"},
	"Fill values": {Desc: "Give the empty values of the file one"}, "Save": {Desc: "Write the file"},
	"Cancel": {Desc: "Go back without it"}, "Back": {Desc: "To what showed before"},
	"Create again": {Desc: "The file was deleted meanwhile"}, "Discard": {Desc: "Throw your changes away"},
	"Compare": {Desc: "Your text with the file"}, "Overwrite": {Desc: "Replace the file with your text"},
	"Load file": {Desc: "Replace your text with the file"}, "Find": {Desc: "Go to the first match"},
	"Search": {Desc: "In all files"}, "Apply": {Desc: "Keep the filter"}, "Stop": {Desc: "End the search"},
	"Load again": {Desc: "Load the file"}, "Try again": {Desc: "Do it once more"}, "Update": {Desc: "Get the newest version"},
	"Done": {Desc: "Back to the list as it was"}, "More": {Desc: "Further actions of this folder"}, "Preview in browser": {Desc: "See this file in your browser"},
	"Safe preview": {Desc: "Without scripts and Internet"}, "Stop preview": {Desc: "End the preview in the browser"},
	"Source": {Desc: "The text of the file as it is"}, "Formatted": {Desc: "Headings, lists and tables drawn, still editable"},
	"Blame": {Desc: "Who changed each line last"}, "Hide blame": {Desc: "Only the text"},
	"Newer version":    {Desc: "Back to where you came from"},
	"Clone repository": {Desc: "Opened as a space"},
	"Add to favorites": {Desc: "In the list of the Files window"}, "Remove from favorites": {Desc: "The entry itself stays"},
	"Previous folder": {Key: "alt+left", Desc: "Back to the folder before"},
	"Next folder":     {Key: "alt+right", Desc: "Forward again"},
	"Folder above":    {Key: "alt+up", Desc: "One folder up"},
	"Type a path":     {Key: "ctrl+l", Desc: "Go to any folder or file"},
}

// uncounted is label without what it counts.
func uncounted(label string) string { return strings.TrimRight(label, " 0123456789") }

func describe(a look.Action) look.Action {
	if a.Label == "Find" && a.Key == barFindName {
		a.Label = "Find name"
	}
	d := about[uncounted(a.Label)]
	a.Label, a.Key = cmp.Or(d.Label, a.Label), cmp.Or(a.Key, d.Key)
	a.Desc = cmp.Or(a.Desc, d.Desc, "Of the marked entry") // the entries of the frame, about its path
	return a
}

// describe says also which machine an upload is from and where a download goes.
func (a *base) describe(x look.Action) look.Action {
	x = describe(x)
	switch x.Label {
	case "Upload", "Upload folder":
		x.Desc = "From " + a.host.Elsewhere()
	case "Download":
		x.Desc = "To " + a.host.Elsewhere()
	}
	return x
}

func opensMenu(a look.Action) bool { return a.Key == barMore }

// buttons are all of the head and the foot, the way back first.
func (a *Area) buttons() (out []look.Action) {
	if p := a.at; p.cmp != nil || p.pick == nil && (p.grep != nil || p.finder != nil || p.searching()) {
		out = append(out, look.Action{Key: "esc", Label: "Back"})
	}
	return append(append(append(out, a.navActions()...), a.headButtons()...), a.footButtons()...)
}

// Actions implements ui.ActionLister.
func (a *Area) Actions() []look.Action { return a.described(slices.DeleteFunc(a.buttons(), opensMenu)) }

func (a *base) described(out []look.Action) []look.Action {
	for i := range out {
		out[i] = a.describe(out[i])
	}
	return out
}

// MenuEntries implements ui.ActionLister.
func (a *Area) MenuEntries() []ui.MenuEntry {
	if p := a.at; !slices.ContainsFunc(a.headButtons(), opensMenu) && !(p.browsing() && p.count() > 0) {
		return nil
	}
	// The list of actions has "Clone repository" everywhere, so the one of the menu would show twice there.
	return ui.MenuEntries(slices.DeleteFunc(a.choices(a.at.about()), func(c ui.Choice) bool { return c.Msg == cloneMsg{} }),
		a.describe)
}

// openMenu opens a menu of the list with the keys of what it offers.
func (a *Area) openMenu(x, y int, choices []ui.Choice) {
	bound := map[string]string{}
	for _, x := range a.Actions() {
		bound[x.Label] = x.Key
	}
	for i, c := range choices {
		label := strings.TrimSuffix(c.Label, "...")
		choices[i].Key = cmp.Or(c.Key, bound[label], about[label].Key)
	}
	a.host.OpenMenu(x, y, choices)
}

// Typing implements ui.ActionLister.
func (a *Area) Typing() bool {
	p := a.at
	switch {
	case p.path != nil:
		return true
	case p.pick != nil:
		return p.pick.browser.Input() == tui.InputText
	case p.grep != nil:
		return p.grep.typing || p.grep.list.Input() == tui.InputText
	case p.finder != nil:
		return p.finder.field() != nil
	}
	return p.browser != nil && p.browser.Input() == tui.InputText
}
