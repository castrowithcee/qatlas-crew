package api

// MethodOverviewRepo reads how one of the repositories of git.repos stands. It reads local data only.
const MethodOverviewRepo = "overview.repo" // GitAt, OverviewRepo

// OverviewTree is how a working tree stands. Names are untrusted.
type OverviewTree struct {
	Branch   string `json:"branch,omitempty"`
	Detached bool   `json:"detached,omitempty"`
	Unborn   bool   `json:"unborn,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Gone     bool   `json:"gone,omitempty"`
	Ahead    int    `json:"ahead,omitempty"`
	Behind   int    `json:"behind,omitempty"`
	Changes  int    `json:"changes,omitempty"`
}

// OverviewRepo is how a repository stands.
type OverviewRepo struct {
	Tree     OverviewTree `json:"tree"`
	Commits  int          `json:"commits,omitempty"`
	Branches int          `json:"branches,omitempty"`
	// Recent are the last commits, without their bodies.
	Recent    []GitCommit        `json:"recent,omitempty"`
	Linked    bool               `json:"linked,omitempty"`
	Worktrees []OverviewWorktree `json:"worktrees,omitempty"`
}

// OverviewWorktree is a linked working tree of a repository. With Inside, Repo names it among those of git.repos.
type OverviewWorktree struct {
	Path   string       `json:"path"`
	Inside bool         `json:"inside,omitempty"`
	Repo   string       `json:"repo,omitempty"`
	Tree   OverviewTree `json:"tree"`
	Error  string       `json:"error,omitempty"`
}
