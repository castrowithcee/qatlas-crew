package git

import "github.com/castrowithcee/qatlas-crew/internal/ui/look"

// about says what the entries of the bar do, by their names.
var about = map[string]string{
	"Stage": "The marked file", "Unstage": "The marked file", "Commit": "What is staged", "Discard": "Throw changes away",
	"Actions": "For the marked entry", "Repo": "Choose another repository", "History": "Commits of this branch",
	"Branches": "Switch, create and fetch",
}

// Actions implements ui.ActionLister.
func (a *Area) Actions() []look.Action {
	out := a.barActions(a.drawn)
	for i := range out {
		out[i].Desc = about[out[i].Label]
	}
	return out
}

// Typing implements ui.ActionLister.
func (a *Area) Typing() bool {
	v := a.current()
	return a.at != nil && a.at.job == nil && v != nil && v.typing()
}
