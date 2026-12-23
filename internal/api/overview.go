package api

// MethodOverviewRepo reads how one of the repositories of git.repos stands. It reads local data only.
const MethodOverviewRepo = "overview.repo" // GitAt, OverviewRepo

// MethodOverviewCode counts the code lines of the commit checked out in one of the repositories of git.repos. It
// answers when the count is done, and one repository is counted at a time.
const MethodOverviewCode = "overview.code" // GitAt, OverviewCode

// OverviewCode is what the files of a commit hold.
type OverviewCode struct {
	Commit string `json:"commit,omitempty"`
	Lines  int    `json:"lines,omitempty"`
	// Languages are the largest first.
	Languages  []OverviewLanguage `json:"languages,omitempty"`
	Incomplete bool               `json:"incomplete,omitempty"`
}

// OverviewLanguage is the code lines of one language.
type OverviewLanguage struct {
	Name  string `json:"name"`
	Lines int    `json:"lines"`
}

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
	// Path is the root of the working tree on the machine of the server.
	Path     string       `json:"path,omitempty"`
	Tree     OverviewTree `json:"tree"`
	Commits  int          `json:"commits,omitempty"`
	Branches int          `json:"branches,omitempty"`
	// Recent are the last commits, without their bodies.
	Recent []GitCommit `json:"recent,omitempty"`
	// Weeks counts the commits of each of the last twelve weeks, the oldest first.
	Weeks     []int              `json:"weeks,omitempty"`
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
