package api

import "maps"

func init() { maps.Copy(fieldDocs, gitStateDocs) }

var gitStateDocs = map[string]string{
	"api.State.git":      "repository of each space whose directory is in one",
	"api.State.folders":  "sums of each space whose directory is in no repository but holds some",
	"api.State.pane_git": "how the directory of the focused pane stands, only if attached",

	"api.Git.branch":   "branch, or the short commit without one, untrusted",
	"api.Git.detached": "no branch is checked out",
	"api.Git.upstream": "the branch has an upstream that ahead and behind count against",
	"api.Git.ahead":    "commits only the branch has",
	"api.Git.behind":   "commits only its upstream has",
	"api.Git.files":    "files that are not as in the last commit",
	"api.Git.added":    "added lines, with those of untracked files",
	"api.Git.removed":  "removed lines",

	"api.GitFolder.repos":       "repositories in the directory",
	"api.GitFolder.files":       "changed files in all of them",
	"api.GitFolder.dirty":       "repositories with changed files",
	"api.GitFolder.unpushed":    "repositories with commits to push",
	"api.GitFolder.unpulled":    "repositories with commits to pull",
	"api.GitFolder.no_upstream": "repositories whose head has no upstream",
	"api.GitFolder.unread":      "repositories git could not read",

	"api.PaneGit.pane":   "focused pane, or the tab in view if that has no terminal",
	"api.PaneGit.dir":    "its directory, untrusted",
	"api.PaneGit.git":    "its repository, unset if it is in none",
	"api.PaneGit.folder": "sums if it holds repositories without being in one",
}
