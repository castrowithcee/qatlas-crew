package api

// Methods that change a repository. Each names the state the client shows, and is refused if that is not the state
// any more.
const (
	MethodGitStage        = "git.stage"         // GitFiles
	MethodGitUnstage      = "git.unstage"       // GitFiles
	MethodGitLines        = "git.lines"         // GitLines
	MethodGitDiscard      = "git.discard"       // GitDiscard, GitDiscarded
	MethodGitCommitLast   = "git.commit.last"   // GitAt, GitLast
	MethodGitCommitCreate = "git.commit.create" // GitCommitCreate, GitCommitted
)

// GitFiles names a file of GitStatus, or all of them.
type GitFiles struct {
	GitAt
	Path string `json:"path,omitempty"`
	All  bool   `json:"all,omitempty"`
	// Revision is that of the file in GitStatus, for all the revision of the status to stage and Staged to take back.
	Revision string `json:"revision"`
}

// GitLines stages lines of a diff, or takes them back with Staged.
type GitLines struct {
	GitAt
	Path     string    `json:"path"`
	Staged   bool      `json:"staged,omitempty"`
	Revision string    `json:"revision"`
	Lines    []GitPick `json:"lines"`
}

// GitPick is a line of a diff: the number of the hunk in all parts and that of the line in it, both from 0.
type GitPick struct {
	Hunk int `json:"hunk"`
	Line int `json:"line"`
}

// GitDiscard gives up what the working tree changes beyond the index. What it holds
// goes into the trash, and nothing changes if no trash takes it. A server without proto.CapFilesTrash keeps a copy in its
// state folder. It needs Confirm.
type GitDiscard struct {
	GitAt
	Path     string `json:"path"`
	Revision string `json:"revision"`
	Confirm  bool   `json:"confirm,omitempty"`
}

// GitDiscarded says how to take a discard back.
type GitDiscarded struct {
	Undo string `json:"undo,omitempty"` // for FilesUndo.Undo
}

// GitLast is the last commit, as a start for changing it.
type GitLast struct {
	Message string `json:"message"`
	// Published says that a remote branch holds the commit.
	Published bool `json:"published,omitempty"`
}

// GitCommitCreate commits what is staged.
type GitCommitCreate struct {
	GitAt
	Message string `json:"message"`
	// Staged is the revision of GitStatus of what the commit shall hold.
	Staged string `json:"staged"`
	Amend  bool   `json:"amend,omitempty"`
	// Rewrite allows amending a commit a remote already has.
	Rewrite bool `json:"rewrite,omitempty"`
}

// The outcomes of git.commit.create.
const (
	CommitDone      = "committed"
	CommitFailed    = "failed"
	CommitPublished = "published" // nothing happened, amending needs Rewrite
)

// GitCommitted is what became of a commit. Summary and Output are untrusted.
type GitCommitted struct {
	Status  string   `json:"status"`
	Summary string   `json:"summary,omitempty"`
	Output  []string `json:"output,omitempty"`
	// Hint says what to do next after a failure.
	Hint string `json:"hint,omitempty"`
}
