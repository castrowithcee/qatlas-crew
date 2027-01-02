package git

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// blameChoices open a changed file with the commit of each line, where it is still there.
func (a *Area) blameChoices(v view, change api.GitChange) []ui.Choice {
	gone := change.Tree == "D" || change.Index == "D" && change.Tree == ""
	// The tab for diffs does not know the folder of its repositories.
	if gone || strings.HasSuffix(change.Path, "/") || a.at.root == "" || !a.client.Blames() {
		return nil
	}
	return []ui.Choice{{Label: "Blame", Msg: action{v, actionBlame, change.Path}}}
}

// blame opens the file path of a repository in its tab.
func (a *Area) blame(repo, path string) {
	a.host.OpenFile(api.FilesAt{Root: look.RepoFolder(a.at.root, repo), Path: path}, ui.FileSpot{Blame: true})
}
