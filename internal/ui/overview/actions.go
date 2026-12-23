package overview

import (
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
	var choices []ui.Choice
	for _, b := range actions {
		if b.id != actionCopy { // it is among those about the path
			choices = append(choices, ui.Choice{Label: b.label, Msg: actionMsg{a.at.space, a.drawn, b.id}})
		}
	}
	a.host.OpenMenu(x, y, append(choices, a.host.PathChoices(api.FilesAt{Space: a.at.space, Path: a.drawn})...))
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
