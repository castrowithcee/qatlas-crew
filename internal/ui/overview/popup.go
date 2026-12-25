package overview

import "github.com/castrowithcee/qatlas-crew/internal/ui/look"

// about says what the entries of the bar do, by their names.
var about = map[string]string{
	"Open as space": "Work in this repository", "Cards": "Show the repositories the other way",
	"Table": "Show the repositories the other way", "Menu": "For the marked repository",
	"Next selection": "All, changed, to push or to pull",
}

// Actions implements ui.ActionLister.
func (a *Area) Actions() []look.Action {
	p := a.at
	if p == nil {
		return nil
	}
	var out []look.Action
	if a.paged {
		out = a.pageButtons()
	} else {
		out = a.listButtons(p, a.prefs.CardsView())
	}
	for i := range out {
		out[i].Desc = about[out[i].Label]
	}
	return out
}

// Typing implements ui.ActionLister.
func (a *Area) Typing() bool { return a.at != nil && a.at.typing && !a.paged }
