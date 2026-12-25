package files

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// about says what the entries of the bar and of the menu do, by their labels, and
// names those in full whose label is too short to be found.
var about = map[string]look.Action{
	"Edit": {Desc: "In the editor of Crew"}, "New": {Label: "New file", Desc: "In the shown folder"},
	"New file": {Desc: "In the shown folder"}, "New folder": {Key: "N", Desc: "In the shown folder"},
	"Rename": {Key: "r", Desc: "The marked entry"}, "Delete": {Key: "d", Desc: "The marked entry"},
	"Open": {Desc: "The marked entry"}, "Filter": {Desc: "By name, in this folder"},
	"Find name": {Desc: "By name, in all folders"}, "Find text": {Desc: "In all files"},
	"New search": {Desc: "In all files"}, "Parent folder": {Desc: "One folder up"},
	"Top folder": {Desc: "Where the list started"}, "Back to space": {Desc: "To the folder of the space"},
	"End sudo": {Desc: "Forget the password"}, "Save": {Desc: "Write the file"},
	"Cancel": {Desc: "Go back without it"}, "Back": {Desc: "To what showed before"},
	"Create again": {Desc: "The file was deleted meanwhile"}, "Discard": {Desc: "Throw your changes away"},
	"Compare": {Desc: "Your text with the file"}, "Overwrite": {Desc: "Replace the file with your text"},
	"Load file": {Desc: "Replace your text with the file"}, "Find": {Desc: "Go to the first match"},
	"Search": {Desc: "In all files"}, "Apply": {Desc: "Keep the filter"}, "Stop": {Desc: "End the search"},
	"Switch column": {Desc: "Show or hide the marked one"}, "Done": {Desc: "Close the list of columns"},
}

func describe(a look.Action) look.Action {
	d := about[a.Label]
	a.Label, a.Key = cmp.Or(d.Label, a.Label), cmp.Or(a.Key, d.Key)
	a.Desc = cmp.Or(d.Desc, "Of the marked entry") // the entries of the frame, about its path
	return a
}

func opensMenu(a look.Action) bool { return a.Key == barMenu }

// Actions implements ui.ActionLister.
func (a *Area) Actions() []look.Action {
	out := slices.DeleteFunc(a.barButtons(), opensMenu)
	for i := range out {
		out[i] = describe(out[i])
	}
	return out
}

// MenuEntries implements ui.ActionLister.
func (a *Area) MenuEntries() []ui.MenuEntry {
	if !slices.ContainsFunc(a.barButtons(), opensMenu) {
		return nil
	}
	return ui.MenuEntries(a.choices(a.at.marked()), describe)
}

// Typing implements ui.ActionLister.
func (a *Area) Typing() bool {
	p := a.at
	switch {
	case p == nil:
		return false
	case p.edit != nil:
		return true
	case p.file != nil:
		return p.file.view != nil && p.file.view.Input() == tui.InputText
	case p.grep != nil:
		return p.grep.typing || p.grep.list.Input() == tui.InputText
	}
	return p.browser != nil && p.browser.Input() == tui.InputText
}
