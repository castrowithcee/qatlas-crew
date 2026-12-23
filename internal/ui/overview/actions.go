package overview

import (
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// The actions of the page of a repository.
const (
	actionGit   = "git"
	actionFiles = "files"
	actionSpace = "space"
	actionCopy  = "copy"
	actionShow  = "details"
)

// What else can be clicked.
const (
	spotBack   = "back"
	spotView   = "view"
	spotFilter = "filter"
	spotClear  = "clear"
	spotSort   = "sort"  // the next order
	spotBy     = "by:"   // one order
	spotOnly   = "only:" // one quick selection
)

var actions = []struct{ id, key, label string }{
	{actionGit, "g", "Git"},
	{actionFiles, "f", "Files"},
	{actionSpace, "o", "Open as space"},
	{actionCopy, "y", "Copy path"},
}

// actionMsg is an action picked in the menu.
type actionMsg struct {
	space    state.ID
	repo, do string
}

func (a *Area) menu(x, y int) {
	choices := make([]ui.Choice, len(actions))
	for i, b := range actions {
		choices[i] = ui.Choice{Label: b.label, Msg: actionMsg{a.at.space, a.drawn, b.id}}
	}
	a.host.OpenMenu(x, y, choices)
}

// repoMenu is the menu of a repository in the list.
func (a *Area) repoMenu(x, y int, repo string) {
	a.host.OpenMenu(x, y, []ui.Choice{
		{Label: "Details", Msg: actionMsg{a.at.space, repo, actionShow}},
		{Label: "Open as space", Msg: actionMsg{a.at.space, repo, actionSpace}},
	})
}

// press does what a button or title names.
func (a *Area) press(id string) {
	p := a.at
	if n, ok := strings.CutPrefix(id, spotBy); ok {
		p.order, _ = strconv.Atoi(n)
		p.sel, p.top = 0, 0
		return
	}
	if n, ok := strings.CutPrefix(id, spotOnly); ok {
		p.only, _ = strconv.Atoi(n)
		p.sel, p.top = 0, 0
		return
	}
	switch id {
	case spotBack:
		p.detail = false
	case spotView:
		a.prefs.SetCardsView(!a.prefs.CardsView())
		p.reveal = true
	case spotFilter:
		p.typing = true
	case spotClear:
		a.filter("")
	case spotSort:
		a.press(spotBy + strconv.Itoa((p.order+1)%len(sortNames)))
	default:
		a.act(p.space, a.drawn, id)
	}
}

// act runs an action on a repository. Those with a path wait for the server to have named it.
func (a *Area) act(space state.ID, repo, do string) {
	path := ""
	if p := a.places[space]; p != nil {
		if r := p.rows[repo]; r != nil && r.data != nil {
			path = r.data.Path
		}
	}
	switch {
	case do == actionShow:
		if p := a.places[space]; p != nil {
			a.details(p, repo)
		}
	case do == actionGit:
		a.host.OpenRepo(space, repo)
	case do == actionFiles:
		var dir []string
		// Files starts at the folder of the space, a repository around it is shown from there.
		if repo != "" && repo != ".." && !strings.HasPrefix(repo, "../") {
			dir = strings.Split(repo, "/")
		}
		a.host.OpenFiles(space, dir)
	case path == "":
	case do == actionSpace:
		a.host.OpenSpace(path)
	case do == actionCopy:
		a.host.Copy(path)
	}
}
