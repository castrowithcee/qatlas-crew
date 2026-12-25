package files

import (
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// about says what the entries of the bar do, by their names.
var about = map[string]string{
	"Edit": "In the editor of Crew", "New": "File in the marked folder", "Actions": "For the marked entry",
	"Filter": "By name, in this folder", "Find name": "By name, in all folders", "Find text": "In all files",
	"Parent folder": "One folder up", "Back to space": "To the folder of the space",
}

// Actions implements ui.ActionLister.
func (a *Area) Actions() []look.Action {
	out := a.barButtons()
	for i := range out {
		out[i].Desc = about[out[i].Label]
	}
	return out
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
