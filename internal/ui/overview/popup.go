package overview

import (
	"cmp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// about says what the entries of the bar and of the menus do, by their labels.
var about = map[string]string{
	"Details": "Of the marked repository", "Open as space": "Work in this repository",
	"Cards": "Show the repositories the other way", "Table": "Show the repositories the other way",
	"Filter": "By name", "Clear filter": "Show all again", "Sort": "Take the next order",
	"Refresh": "Ask the server again", "Back": "To the list",
	"Git": "Show this repository there", "Files": "Show this repository there",
	"Copy path":      "The full path of the repository",
	"Limits":         "For all projects or only this one",
	"Copy list":      "As text for a chat, with sizes and limits, only the checked ones if any",
	"Copy this line": "The size and limit of this one", "Open": "This file", "Update": "Update qcrew",
}

func describe(a look.Action) look.Action {
	name, _, _ := strings.Cut(a.Label, ":")
	a.Desc = cmp.Or(about[name], "Of the repository") // the entries of the frame, about its path
	return a
}

// Actions implements ui.ActionLister.
func (a *Area) Actions() []look.Action {
	p := a.at
	if p == nil {
		return nil
	}
	var out []look.Action
	if a.large {
		out = append(a.largeActions(), look.Action{ID: spotBack, Key: "esc", Label: "Back"})
	} else if a.paged {
		out = pageActions()
		if a.backed {
			out = append(out, look.Action{ID: spotBack, Key: "esc", Label: "Back"})
		}
	} else {
		out = append(a.listActions(p), look.Action{ID: spotFilter, Key: "/", Label: "Filter"})
	}
	for i := range out {
		out[i] = describe(out[i])
	}
	return out
}

// MenuEntries implements ui.ActionLister.
func (a *Area) MenuEntries() []ui.MenuEntry {
	switch p := a.at; {
	case p == nil:
		return nil
	case a.large && p.large != nil:
		return ui.MenuEntries(a.largeChoices(p.large.cur), describe)
	case a.paged:
		return ui.MenuEntries(a.pageChoices(), describe)
	case p.typing || p.sel < 0 || p.sel >= len(a.items) || a.items[p.sel].pane != "":
		return nil
	}
	return ui.MenuEntries(a.repoChoices(a.items[a.at.sel]), describe)
}

// Typing implements ui.ActionLister.
func (a *Area) Typing() bool { return a.at.typing && !a.paged }

// iconStyles draw the icons of the actions.
func (a *Area) iconStyles() tui.Styles {
	if a.host == nil {
		return a.styles
	}
	return a.host.WithIcons(a.styles)
}

// Icons implements ui.IconArea.
func (a *Area) Icons() map[tui.IconName]uv.Style {
	out := map[tui.IconName]uv.Style{}
	for _, name := range look.IconNames() {
		out[name] = uv.Style{} // they take the style of their button
	}
	return out
}
