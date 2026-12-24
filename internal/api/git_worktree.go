package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods for the worktrees of a repository. An open worktree is a group under the space of its repository, and the
// ID of a group can be used wherever the file and git methods take a space.
const (
	MethodGitWorktrees       = "git.worktrees"        // WorktreesRead, GitWorktrees
	MethodGitWorktreeSuggest = "git.worktree.suggest" // WorktreeSuggest, WorktreeSuggestion
	MethodGitWorktreeCreate  = "git.worktree.create"  // WorktreeCreate, WorktreeOpened
	MethodGitWorktreeOpen    = "git.worktree.open"    // WorktreeOpen, WorktreeOpened
	MethodGitWorktreeCheck   = "git.worktree.check"   // WorktreeAt, WorktreeCheck
	MethodGitWorktreeRemove  = "git.worktree.remove"  // WorktreeRemove, WorktreeRemoved
	MethodGroupClose         = "group.close"          // Target, -
)

// WorktreesRead names the repository whose worktrees to list, by Dir or else by GitAt. Without both it is that of the
// space in view.
type WorktreesRead struct {
	GitAt
	Dir string `json:"dir,omitempty"` // absolute
}

// GitWorktrees are the worktrees of one repository.
type GitWorktrees struct {
	Root      string        `json:"root"`
	Worktrees []GitWorktree `json:"worktrees"`
}

// GitWorktree is one worktree. Its names are untrusted.
type GitWorktree struct {
	Path     string   `json:"path"`
	Branch   string   `json:"branch,omitempty"`
	Detached bool     `json:"detached,omitempty"`
	Main     bool     `json:"main,omitempty"`
	Locked   bool     `json:"locked,omitempty"`
	LockedBy string   `json:"locked_by,omitempty"`
	Prunable bool     `json:"prunable,omitempty"`
	Space    state.ID `json:"space,omitempty"`
	Group    state.ID `json:"group,omitempty"`
}

// WorktreeSuggest asks for a branch and a folder for a new worktree.
type WorktreeSuggest struct {
	GitAt
	Branch string `json:"branch,omitempty"`
}

// WorktreeSuggestion is what to create a worktree with.
type WorktreeSuggestion struct {
	Branch string `json:"branch"`
	Path   string `json:"path"`
}

// WorktreeCreate creates a worktree and opens it. The repository is named as in WorktreesRead.
type WorktreeCreate struct {
	GitAt
	Dir    string `json:"dir,omitempty"`
	Branch string `json:"branch"`
	New    bool   `json:"new,omitempty"`
	// Reuse checks an existing local branch out and creates a missing one, and allows an empty Branch.
	Reuse bool   `json:"reuse,omitempty"`
	Base  string `json:"base,omitempty"`
	Path  string `json:"path,omitempty"`
	Label string `json:"label,omitempty"`
	Focus bool   `json:"focus,omitempty"`
}

// WorktreeOpen opens a worktree that exists, named by Path or Branch. The repository is named as in WorktreesRead.
type WorktreeOpen struct {
	GitAt
	Dir    string `json:"dir,omitempty"`
	Path   string `json:"path,omitempty"`
	Branch string `json:"branch,omitempty"`
	Label  string `json:"label,omitempty"`
	Focus  bool   `json:"focus,omitempty"`
}

// WorktreeOpened is the outcome of creating or opening. With status failed, Path is set where the worktree exists.
type WorktreeOpened struct {
	Status string   `json:"status"` // ActionDone or ActionFailed
	Path   string   `json:"path,omitempty"`
	Branch string   `json:"branch,omitempty"`
	Space  state.ID `json:"space,omitempty"`
	Group  state.ID `json:"group,omitempty"`
	Tab    state.ID `json:"tab,omitempty"`
	Pane   state.ID `json:"pane,omitempty"`
	// AlreadyOpen says that the worktree had its group, or is the folder of the space.
	AlreadyOpen bool     `json:"already_open,omitempty"`
	Output      []string `json:"output,omitempty"`
	Hint        string   `json:"hint,omitempty"`
}

// WorktreeAt names a worktree of a repository.
type WorktreeAt struct {
	GitAt
	Path string `json:"path"`
}

// WorktreeCheck is what removing a worktree would end and lose.
type WorktreeCheck struct {
	Revision     string            `json:"revision"`
	Path         string            `json:"path"`
	Branch       string            `json:"branch,omitempty"`
	Detached     bool              `json:"detached,omitempty"`
	Modified     int               `json:"modified,omitempty"`
	Added        int               `json:"added,omitempty"`
	Files        []string          `json:"files,omitempty"`
	Ignored      int               `json:"ignored,omitempty"`
	IgnoredNames []string          `json:"ignored_names,omitempty"`
	Submodules   bool              `json:"submodules,omitempty"`
	Agents       []WorktreeProgram `json:"agents,omitempty"`
	Programs     []WorktreeProgram `json:"programs,omitempty"`
	NeedsConfirm bool              `json:"needs_confirm,omitempty"`
}

// WorktreeProgram is a program that runs in a worktree.
type WorktreeProgram struct {
	Space  state.ID `json:"space"`
	Pane   state.ID `json:"pane"`
	Name   string   `json:"name"`
	Status string   `json:"status,omitempty"`
	Group  bool     `json:"group,omitempty"`
}

// WorktreeRemove removes a worktree as WorktreeCheck showed it.
type WorktreeRemove struct {
	GitAt
	Path     string `json:"path"`
	Revision string `json:"revision"`
	Confirm  bool   `json:"confirm,omitempty"`
}

// WorktreeRemoved is the outcome of a removal.
type WorktreeRemoved struct {
	Status string         `json:"status"` // ActionDone or ActionFailed
	Output []string       `json:"output,omitempty"`
	Hint   string         `json:"hint,omitempty"`
	Check  *WorktreeCheck `json:"check,omitempty"`
}
