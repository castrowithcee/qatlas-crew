package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods that read the repositories in the folder of a space. A client asks again for the status and the branches
// with the revision it has, to learn cheaply whether something changed.
const (
	MethodGitRepos      = "git.repos"       // GitReposList, GitRepos
	MethodGitStatus     = "git.status"      // GitStatusRead, GitStatus
	MethodGitDiff       = "git.diff"        // GitDiffRead, GitDiff
	MethodGitLog        = "git.log"         // GitLogRead, GitHistory
	MethodGitCommit     = "git.commit"      // GitCommitRead, GitCommitFiles
	MethodGitCommitDiff = "git.commit.diff" // GitCommitDiffRead, GitDiff
	MethodGitBranches   = "git.branches"    // GitBranchesRead, GitBranches
)

// GitReposList asks for the repositories in the folder of a space, or of what else FilesAt.Space may name.
type GitReposList struct {
	Space state.ID `json:"space"`
}

// GitRepos are the repositories in the folder of a space and the one around it. Paths are untrusted.
type GitRepos struct {
	Root      string   `json:"root"`
	Repos     []string `json:"repos"`
	Truncated bool     `json:"truncated,omitempty"`
}

// GitAt names one of the repositories of GitRepos, for the same Space.
type GitAt struct {
	Space state.ID `json:"space"`
	Repo  string   `json:"repo,omitempty"`
}

// GitStatusRead asks for everything that is not committed.
type GitStatusRead struct {
	GitAt
	Revision string `json:"revision,omitempty"`
}

// GitStatus is how a working tree stands. With Unchanged only Revision is set. Names are untrusted.
type GitStatus struct {
	Revision  string      `json:"revision"`
	Unchanged bool        `json:"unchanged,omitempty"`
	Branch    string      `json:"branch,omitempty"`
	Detached  bool        `json:"detached,omitempty"`
	Commit    string      `json:"commit,omitempty"`
	Upstream  string      `json:"upstream,omitempty"`
	Ahead     int         `json:"ahead,omitempty"`
	Behind    int         `json:"behind,omitempty"`
	Merging   bool        `json:"merging,omitempty"`
	Changes   []GitChange `json:"changes,omitempty"`
	Total     int         `json:"total,omitempty"`
	Truncated bool        `json:"truncated,omitempty"`
	// Staged changes with what the next commit holds.
	Staged string `json:"staged,omitempty"`
}

// GitChange is a file that differs. Index and Tree hold the letters of git, such as M, A, D, R, C or T.
type GitChange struct {
	Path      string `json:"path"`
	From      string `json:"from,omitempty"`
	Index     string `json:"index,omitempty"`
	Tree      string `json:"tree,omitempty"`
	Untracked bool   `json:"untracked,omitempty"`
	Unmerged  bool   `json:"unmerged,omitempty"`
	Submodule bool   `json:"submodule,omitempty"`
	// Revision changes with the file, its content and what is staged of it.
	Revision string `json:"revision,omitempty"`
}

// GitDiffRead asks for the diff of a changed file of GitStatus, from line Offset on.
type GitDiffRead struct {
	GitAt
	Path   string `json:"path"`
	Staged bool   `json:"staged,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

// GitDiff is a part of the diff of one file. Its lines are untrusted.
type GitDiff struct {
	// Revision changes with the diff, so parts of different ones are not put together.
	Revision string    `json:"revision"`
	Binary   bool      `json:"binary,omitempty"`
	Cut      bool      `json:"cut,omitempty"`
	OldMode  string    `json:"old_mode,omitempty"`
	NewMode  string    `json:"new_mode,omitempty"`
	Hunks    []GitHunk `json:"hunks,omitempty"`
	Total    int       `json:"total,omitempty"`
	Next     int       `json:"next,omitempty"`
}

// GitHunk is a part of a file with what changed there. Each of Lines starts with ' ', '+' or '-'.
type GitHunk struct {
	OldStart int      `json:"old_start"`
	OldLines int      `json:"old_lines"`
	NewStart int      `json:"new_start"`
	NewLines int      `json:"new_lines"`
	Section  string   `json:"section,omitempty"`
	Resumed  bool     `json:"resumed,omitempty"`
	Lines    []string `json:"lines"`
	// NoBreak and Shortened are indexes into Lines.
	NoBreak   []int `json:"no_break,omitempty"`
	Shortened []int `json:"shortened,omitempty"`
}

// GitLogRead asks for a page of the history.
type GitLogRead struct {
	GitAt
	From  string `json:"from,omitempty"`
	Path  string `json:"path,omitempty"`
	Skip  int    `json:"skip,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

// GitHistory is a page of the history, the newest commit first.
type GitHistory struct {
	Commits []GitCommit `json:"commits"`
	Next    int         `json:"next,omitempty"`
}

// GitCommit is a commit. All its texts are untrusted.
type GitCommit struct {
	ID      string   `json:"id"`
	Parent  string   `json:"parent,omitempty"`
	Merge   bool     `json:"merge,omitempty"`
	Author  string   `json:"author"`
	When    int64    `json:"when"` // Unix time in milliseconds
	Refs    string   `json:"refs,omitempty"`
	Remotes []string `json:"remotes,omitempty"`
	Subject string   `json:"subject"`
	Body    string   `json:"body,omitempty"`
}

// GitCommitRead asks for a commit and the files it changes.
type GitCommitRead struct {
	GitAt
	Commit string `json:"commit"`
}

// GitCommitFiles is a commit and what it changes against its first parent. Index of each file holds the kind.
type GitCommitFiles struct {
	Commit    GitCommit   `json:"commit"`
	Files     []GitChange `json:"files"`
	Total     int         `json:"total,omitempty"`
	Truncated bool        `json:"truncated,omitempty"`
}

// GitCommitDiffRead asks for the diff of a file of GitCommitFiles, from line Offset on.
type GitCommitDiffRead struct {
	GitAt
	Commit string `json:"commit"`
	Path   string `json:"path"`
	Offset int    `json:"offset,omitempty"`
}

// GitBranchesRead asks for all branches.
type GitBranchesRead struct {
	GitAt
	Revision string `json:"revision,omitempty"`
}

// GitBranches are the branches, those changed last first. With Unchanged only Revision is set.
type GitBranches struct {
	Revision  string      `json:"revision"`
	Unchanged bool        `json:"unchanged,omitempty"`
	Branches  []GitBranch `json:"branches,omitempty"`
	Total     int         `json:"total,omitempty"`
	Truncated bool        `json:"truncated,omitempty"`
}

// GitBranch is a local branch or the copy of one on a remote. Names are untrusted.
type GitBranch struct {
	Name     string `json:"name"`
	Remote   bool   `json:"remote,omitempty"`
	Current  bool   `json:"current,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Gone     bool   `json:"gone,omitempty"`
	Ahead    int    `json:"ahead,omitempty"`
	Behind   int    `json:"behind,omitempty"`
	When     int64  `json:"when"` // of the last commit, Unix time in milliseconds
	Subject  string `json:"subject,omitempty"`
}
