package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Git is how the repository of a directory stands. For a space that is the
// directory of the first pane in its first tab. The names come from a
// repository and are untrusted.
type Git struct {
	// Branch is the branch, or the short commit if Detached.
	Branch   string `json:"branch"`
	Detached bool   `json:"detached,omitempty"`
	// Upstream says that the branch has one, which Ahead and Behind count
	// against. Without it, two zeros do not say that everything is pushed.
	Upstream bool `json:"upstream,omitempty"`
	// Ahead and Behind count the commits only the branch or only its upstream has.
	Ahead  int `json:"ahead,omitempty"`
	Behind int `json:"behind,omitempty"`
	// Files counts the files that are not as in the last commit, Added and
	// Removed their lines, those of untracked files as added.
	Files   int `json:"files,omitempty"`
	Added   int `json:"added,omitempty"`
	Removed int `json:"removed,omitempty"`
}

// GitFolder sums up the repositories in a directory that is in none itself. It
// is read far less often than a single repository.
type GitFolder struct {
	Repos int `json:"repos"`
	// Files sums the changed files of all of them.
	Files int `json:"files,omitempty"`
	// Dirty, Unpushed and Unpulled count the repositories with changed files,
	// with commits to push and with commits to pull.
	Dirty    int `json:"dirty,omitempty"`
	Unpushed int `json:"unpushed,omitempty"`
	Unpulled int `json:"unpulled,omitempty"`
	// NoUpstream counts those whose branch has none, or has no branch, and
	// Unread those git could not be asked about. Neither is in the other sums
	// of commits, and Unread ones are in no sum at all.
	NoUpstream int `json:"no_upstream,omitempty"`
	Unread     int `json:"unread,omitempty"`
}

// PaneGit is how the directory stands that the pane a client has focused is
// in. Git is set in a repository, Folder for a directory with repositories in
// it, and neither without git. In a tab without a terminal it is about the folder that
// shows, and Pane is the tab.
type PaneGit struct {
	Pane   state.ID   `json:"pane"`
	Dir    string     `json:"dir,omitempty"` // untrusted
	Git    *Git       `json:"git,omitempty"`
	Folder *GitFolder `json:"folder,omitempty"`
}

// EventPaneGit tells a client in the foreground that State.PaneGit has changed, with
// the new value in Event.PaneGit. It is not part of the event log, like
// EventClipboard.
const EventPaneGit = "client.git"
