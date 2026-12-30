package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods for branches, the stash and the remote. git.fetch, git.pull, git.push and git.clone only start a job of the server,
// which git.job.read follows. There is no force push.
const (
	MethodGitBranchCreate = "git.branch.create" // GitBranchCreate, GitDone
	MethodGitBranchSwitch = "git.branch.switch" // GitBranchSwitch, GitDone
	MethodGitStashList    = "git.stash.list"    // GitStashRead, GitStashes
	MethodGitStashPush    = "git.stash.push"    // GitStashPush, GitDone
	MethodGitStashApply   = "git.stash.apply"   // GitStashUse, GitDone
	MethodGitStashPop     = "git.stash.pop"     // GitStashUse, GitDone
	MethodGitStashDrop    = "git.stash.drop"    // GitStashUse, GitDone
	MethodGitFetch        = "git.fetch"         // GitAt, GitStarted
	MethodGitPull         = "git.pull"          // GitSync, GitStarted
	MethodGitPush         = "git.push"          // GitSync, GitStarted
	MethodGitClone        = "git.clone"         // GitClone, GitStarted
	MethodGitClones       = "git.clones"        // GitClones
	MethodGitJobRead      = "git.job.read"      // GitJobRead, GitJob
	MethodGitJobCancel    = "git.job.cancel"    // GitJobRef
)

// GitClone clones a repository into the new folder Name in the folder Dir and opens it as a space. The login is that of
// Git on the machine of the server. The job goes on if the client leaves.
type GitClone struct {
	// Address is https://, ssh:// or user@host:path and holds no password.
	Address string `json:"address"`
	Dir     string `json:"dir"`
	Name    string `json:"name"`
}

// GitClones are the clones that run, the oldest first.
type GitClones struct {
	Clones []GitCloneRun `json:"clones,omitempty"`
}

// GitCloneRun is a clone that runs. Address holds no password.
type GitCloneRun struct {
	Job     string `json:"job"`
	Address string `json:"address"`
	Dir     string `json:"dir"`
	Name    string `json:"name"`
}

// GitBranchCreate makes a branch at the commit that is checked out and switches to it.
type GitBranchCreate struct {
	GitAt
	Name string `json:"name"`
}

// GitBranchSwitch checks out a branch of git.branches. A remote one gets a local branch that follows it.
type GitBranchSwitch struct {
	GitAt
	Name   string `json:"name"`
	Remote bool   `json:"remote,omitempty"`
}

// The outcomes of an action.
const (
	ActionDone   = "done"
	ActionFailed = "failed"
)

// GitDone is what became of an action. Output is untrusted.
type GitDone struct {
	Status string   `json:"status"`
	Output []string `json:"output,omitempty"`
	// Hint says what to do next after a failure.
	Hint string `json:"hint,omitempty"`
}

// GitStashRead asks for the stash.
type GitStashRead struct {
	GitAt
	Revision string `json:"revision,omitempty"`
}

// GitStashes is the stash, the newest entry first. With Unchanged only Revision is set.
type GitStashes struct {
	Revision  string     `json:"revision"`
	Unchanged bool       `json:"unchanged,omitempty"`
	Stashes   []GitStash `json:"stashes,omitempty"`
	Total     int        `json:"total,omitempty"`
	Truncated bool       `json:"truncated,omitempty"`
}

// GitStash is an entry of the stash. Message is untrusted.
type GitStash struct {
	Ref     string `json:"ref"`
	Message string `json:"message"`
	When    int64  `json:"when"` // Unix time in milliseconds
}

// GitStashPush saves the changes and takes them out of the working tree.
type GitStashPush struct {
	GitAt
	Message   string `json:"message,omitempty"`
	Untracked bool   `json:"untracked,omitempty"`
}

// GitStashUse names an entry of git.stash.list, as of the revision of that list.
type GitStashUse struct {
	GitAt
	Ref      string `json:"ref"`
	Revision string `json:"revision"`
	// Confirm is needed to drop an entry.
	Confirm bool `json:"confirm,omitempty"`
}

// GitSync pulls or pushes the branch that is checked out.
type GitSync struct {
	GitAt
	Branch string `json:"branch"`
}

// GitStarted is a job of the server.
type GitStarted struct {
	Job string `json:"job"`
}

// GitJobRef names a job.
type GitJobRef struct {
	Job string `json:"job"`
}

// GitJobRead asks for the output of a job from line From on. The answer waits a moment for something new.
type GitJobRead struct {
	Job  string `json:"job"`
	From int    `json:"from,omitempty"`
}

// GitJob is how a job stands. Lines and Progress are untrusted and hold no credentials of remote addresses. A job
// that has ended is forgotten once it was read with Done, except a clone, which others may follow too.
type GitJob struct {
	Lines    []string `json:"lines,omitempty"`
	Next     int      `json:"next"`
	Progress string   `json:"progress,omitempty"`
	Percent  int      `json:"percent,omitempty"`
	Done     bool     `json:"done,omitempty"`
	Failed   bool     `json:"failed,omitempty"`
	Hint     string   `json:"hint,omitempty"`
	// Login, Leftover and Space are those of git.clone.
	Login    bool     `json:"login,omitempty"`
	Leftover string   `json:"leftover,omitempty"`
	Space    state.ID `json:"space,omitempty"`
}
