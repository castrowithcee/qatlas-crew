package overview

import (
	"cmp"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const keyMenu = "m"

// about says what the entries of the bar and of the menus do, by their labels.
var about = map[string]string{
	"Details": "Of the marked repository", "Open as space": "Work in this repository",
	"Cards": "Show the repositories the other way", "Table": "Show the repositories the other way",
	"Filter": "By name", "Clear filter": "Show all again", "Sort": "Take the next order",
	"Next selection": "All, changed, to push or to pull", "Done": "Keep the filter", "Back": "To the list",
	"Git": "Show this repository there", "Files": "Show this repository there",
}

func describe(a look.Action) look.Action {
	name, _, _ := strings.Cut(a.Label, ":")
	a.Desc = cmp.Or(about[name], "Of the repository") // the entries of the frame, about its path
	return a
}

// Actions implements ui.ActionLister.
func (a *Area) Actions() (out []look.Action) {
	p := a.at
	if p == nil {
		return nil
	}
	all := a.pageButtons()
	if !a.paged {
		all = a.listButtons(p, a.prefs.CardsView())
	}
	for _, b := range all {
		if b.Key != keyMenu {
			out = append(out, describe(b))
		}
	}
	return out
}

// MenuEntries implements ui.ActionLister.
func (a *Area) MenuEntries() []ui.MenuEntry {
	switch p := a.at; {
	case p == nil:
		return nil
	case a.paged:
		return ui.MenuEntries(a.pageChoices(), describe)
	case p.typing || p.sel < 0 || p.sel >= len(a.items) || a.items[p.sel].pane != "":
		return nil
	}
	return ui.MenuEntries(a.repoChoices(a.items[a.at.sel]), describe)
}

// Typing implements ui.ActionLister.
func (a *Area) Typing() bool { return a.at != nil && a.at.typing && !a.paged }
