package overview

import (
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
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
	spotBack    = "back"
	spotView    = "view"
	spotFilter  = "filter"
	spotSort    = "sort" // the next order
	spotBy      = "by:"  // one order
	spotRefresh = "refresh"
	spotClear   = "clear"
	spotOnly    = "only:" // one quick selection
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

func (a *Area) menu(x, y int) { a.host.OpenMenu(x, y, a.pageChoices()) }

// pageChoices are what can be done with the repository of the page.
func (a *Area) pageChoices() []ui.Choice {
	var choices []ui.Choice
	for _, b := range actions {
		if b.id != actionCopy { // it is among those about the path
			choices = append(choices, ui.Choice{Label: b.label, Msg: actionMsg{a.at.space, a.drawn, b.id}, Key: b.key})
		}
	}
	return append(append(choices, ui.Choice{}), a.pathChoices(target{repo: a.drawn})...)
}

// pathChoices are those about the folder of a repository or working tree.
func (a *Area) pathChoices(t target) []ui.Choice {
	at := api.FilesAt{Space: a.at.space, Path: t.repo}
	if t.tree != "" {
		at = api.FilesAt{Space: a.at.space, Root: t.tree}
	}
	return a.host.PathChoices(at)
}

// repoMenu is the menu of a repository in the list.
func (a *Area) repoMenu(x, y int, t target) { a.host.OpenMenu(x, y, a.repoChoices(t)) }

func (a *Area) repoChoices(t target) []ui.Choice {
	return append([]ui.Choice{
		{Label: "Details", Msg: actionMsg{a.at.space, t.repo, actionShow}, Key: "enter"},
		{Label: "Open as space", Msg: actionMsg{a.at.space, t.repo, actionSpace}},
		{},
	}, a.pathChoices(t)...)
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
	case spotRefresh:
		a.retry(p)
		a.load(p)
		a.count()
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
		a.host.CopyPath(path)
	}
}
