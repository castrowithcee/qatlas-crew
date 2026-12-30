package git

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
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
	a.host.OpenFile(api.FilesAt{Root: repoFolder(a.at.root, repo), Path: path}, ui.FileSpot{Blame: true})
}

// repoFolder is the folder of repo, named from root as git.repos does: below it, or with ".." around it. The machine
// of root may be one with Windows.
func repoFolder(root, repo string) string {
	sep := "/"
	if !strings.HasPrefix(root, "/") {
		sep = `\`
	}
	out := strings.TrimRight(root, sep)
	for _, part := range strings.Split(repo, "/") {
		switch part {
		case "":
		case "..":
			out = out[:max(strings.LastIndex(out, sep), 0)]
		default:
			out += sep + part
		}
	}
	if !strings.Contains(out, sep) {
		out += sep // the top, such as "/" or "C:\"
	}
	return out
}
