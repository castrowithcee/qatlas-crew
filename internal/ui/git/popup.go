package git

import (
	"cmp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// about says what the entries of the bar and of the menus do, by their labels,
// and names those in full whose label is too short to be found.
var about = map[string]look.Action{
	"Changes": {Desc: "What differs from the last commit"}, "History": {Desc: "Commits of this branch"},
	"Branches": {Desc: "Switch, create and fetch"}, "Stashes": {Desc: "Changes put aside"},
	"Find": {Desc: "A file by its name"}, "Back": {Desc: "To what showed before"},
	"Close": {Desc: "Close the report"}, "Cancel": {Desc: "Stop what runs"}, "More": {Desc: "Further actions of this view"},

	"Stage": {Label: "Stage file"}, "Unstage": {Label: "Unstage file"},
	"Stage file": {Desc: "The marked one"}, "Unstage file": {Desc: "The marked one"},
	"Stage line": {Desc: "The marked one"}, "Unstage line": {Desc: "The marked one"},
	"Stage lines": {Label: "Stage marked lines"}, "Unstage lines": {Label: "Unstage marked lines"},
	"Stage all": {Desc: "All changed files"}, "Unstage all": {Desc: "All staged files"},
	"Stage marked lines": {Desc: "Of the shown diff"}, "Unstage marked lines": {Desc: "Of the shown diff"},
	"Stage hunk": {Desc: "The marked part of the file"}, "Unstage hunk": {Desc: "The marked part of the file"},
	"Mark": {Label: "Mark line", Desc: "For staging several at once"}, "Discard": {Label: "Discard changes"},
	"Discard changes": {Desc: "Throw those of the marked file away"},
	"Commit":          {Desc: "Write a message for what is staged"}, "Amend": {Label: "Amend last commit"},
	"Amend last commit": {Desc: "Add what is staged to it"}, "Discard message": {Desc: "Leave without a commit"},

	"Diff": {Label: "Show diff"}, "Show diff": {Desc: "Of the marked file"}, "Next change": {Desc: "In the shown diff"},
	"Side by side": {Desc: "Turn the diff"}, "Below each other": {Desc: "Turn the diff"},
	"Show commit": {Desc: "The marked one"}, "All files": {Desc: "Commits of every file"},
	"Current branch": {Desc: "Its commits"}, "Copy hash": {Desc: "Of the commit"},
	"History of this file": {Desc: "Its commits"},
	"Blame":                {Desc: "Who changed each line last"},

	"Compare":              {Desc: "Two commits or branches"},
	"Cancel compare":       {Desc: "Choose no commits"},
	"Compare with now":     {Desc: "With the checked out commit"},
	"Compare with another": {Desc: "Choose the second commit"},
	"Swap sides":           {Desc: "The old side becomes the new one"},
	"Full difference":      {Desc: "Everything that differs, also what the other branch changed"},
	"Since common base":    {Desc: "Only what this branch changed since they split"},

	"Switch":                {Label: "Switch to this branch"},
	"Show history":          {Label: "History of this branch"},
	"Switch to this branch": {Desc: "The marked one"}, "History of this branch": {Desc: "The marked one"},
	"New branch": {Desc: "From the marked one"}, "Fetch": {Desc: "Look what is new at the server"},
	"Pull": {Desc: "Take in what is new"}, "Push": {Desc: "Send your commits"}, "Copy name": {Desc: "Of the branch"},

	"Stash changes":  {Desc: "Put them aside"},
	"With new files": {Label: "Stash changes and new files"}, "Apply": {Label: "Apply and keep"},
	"Stash changes and new files": {Desc: "Put them aside"}, "Apply and keep": {Desc: "The marked stash"},
	"Pop": {Desc: "Apply the marked stash and drop it"}, "Drop": {Desc: "Throw the marked stash away"},
}

func describe(a look.Action) look.Action {
	name, _, _ := strings.Cut(a.Label, " ↑") // Push and Pull with their number
	name, _, _ = strings.Cut(name, " ↓")
	d := about[name]
	a.Label = cmp.Or(d.Label, name)
	a.Desc = cmp.Or(d.Desc, about[d.Label].Desc, "What is marked")
	return a
}

func opensMenu(a look.Action) bool { return a.ID == buttonActions }

// Actions implements ui.ActionLister.
func (a *Area) Actions() []look.Action {
	var out []look.Action
	for _, b := range a.bottom() {
		out = append(out, look.Action{ID: b.ID, Label: b.Label, Answer: true})
	}
	out = append(out, slices.DeleteFunc(a.barActions(a.drawn), opensMenu)...)
	if v := a.current(); v != nil && a.at.job == nil && v.way(a.drawn) != "" {
		out = append(out, look.Action{ID: buttonBack, Key: "esc", Label: "Back"})
	}
	for i := range out {
		out[i] = describe(out[i])
	}
	return out
}

// MenuEntries implements ui.ActionLister.
func (a *Area) MenuEntries() []ui.MenuEntry {
	v := a.current()
	if v == nil || a.at.job != nil {
		return nil
	}
	return ui.MenuEntries(v.more(), describe)
}

// Typing implements ui.ActionLister.
func (a *Area) Typing() bool {
	v := a.current()
	return a.at.job == nil && v != nil && v.typing()
}
