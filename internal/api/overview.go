package api

// MethodOverviewRepo reads how one of the repositories of git.repos stands. It reads local data only.
const MethodOverviewRepo = "overview.repo" // GitAt, OverviewRepo

// MethodOverviewCode counts the code lines of the commit checked out in one of the repositories of git.repos. It
// answers when the count is done, and one repository is counted at a time.
const MethodOverviewCode = "overview.code" // GitAt, OverviewCode

// MethodOverviewLarge measures one of the repositories of git.repos, uncommitted changes included, and says what is over
// the shared limits. Repo may also be empty for a folder of a space without git and without repositories. A server
// without proto.CapLargeFiles lacks it. A client that has asked gets EventLargeFiles when the answer changes.
const MethodOverviewLarge = "overview.large" // OverviewLargeRead, OverviewLarge

// EventLargeFiles tells a client that the answer of MethodOverviewLarge for Event.Space and Event.Large.Repo is
// another one now.
const EventLargeFiles = "client.large"

// What OverviewLargeRead.All asks for.
const (
	LargeAllFiles     = "files"
	LargeAllFunctions = "functions"
)

// OverviewLargeRead asks for what is over its limits. With All set it asks for every file or every function.
type OverviewLargeRead struct {
	GitAt
	All string `json:"all,omitempty"`
}

// OverviewLarge is what of a repository is over its limits.
type OverviewLarge struct {
	// Off says that showing it is switched off in the shared limits, nothing is measured then.
	Off      bool   `json:"off,omitempty"`
	Revision string `json:"revision,omitempty"`
	// Files and Functions count what is over a limit, AllFiles and AllFunctions what was measured.
	Files        int                  `json:"files,omitempty"`
	Functions    int                  `json:"functions,omitempty"`
	AllFiles     int                  `json:"all_files,omitempty"`
	AllFunctions int                  `json:"all_functions,omitempty"`
	Entries      []OverviewLargeEntry `json:"entries,omitempty"` // the most lines first
	Truncated    bool                 `json:"truncated,omitempty"`
}

// OverviewLargeEntry is a file, or a function of one. Path and Function are untrusted. A limit of zero is none.
type OverviewLargeEntry struct {
	Path     string `json:"path"` // below the root of the repository, with "/"
	Function string `json:"function,omitempty"`
	Line     int    `json:"line,omitempty"` // where the function starts
	Lines    int    `json:"lines"`
	// Chars, Tokens and Changes are of files only.
	Chars         int                   `json:"chars,omitempty"`
	Tokens        int                   `json:"tokens,omitempty"`
	Changes       int                   `json:"changes,omitempty"` // commits of the last 30 days
	Complexity    int                   `json:"complexity,omitempty"`
	MaxLines      int                   `json:"max_lines,omitempty"`
	MaxChars      int                   `json:"max_chars,omitempty"`
	MaxComplexity int                   `json:"max_complexity,omitempty"`
	Over          []OverviewLargeExcess `json:"over,omitempty"`
	Text          string                `json:"text"` // the line for copying
}

// OverviewLargeExcess is a value over its limit.
type OverviewLargeExcess struct {
	Rule  string `json:"rule"`
	Value int    `json:"value"`
	Limit int    `json:"limit"`
}

// OverviewLargeNews is how the answer for a repository stands now.
type OverviewLargeNews struct {
	Repo      string `json:"repo,omitempty"`
	Revision  string `json:"revision,omitempty"`
	Off       bool   `json:"off,omitempty"`
	Files     int    `json:"files,omitempty"`
	Functions int    `json:"functions,omitempty"`
}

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
