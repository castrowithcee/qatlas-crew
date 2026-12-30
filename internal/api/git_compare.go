package api

// Methods that compare two states of a repository.
const (
	MethodGitCompare     = "git.compare"      // GitCompareRead, GitCompare
	MethodGitCompareDiff = "git.compare.diff" // GitCompareDiffRead, GitDiff
)

// The reasons why a comparison since the common base cannot be made.
const (
	CompareNoBase  = "no_base"
	CompareShallow = "shallow"
)

// GitCompareRead asks what differs between two states. Each of Old and New is the hash of a commit, "HEAD" for the
// checked out one or the full name of a branch.
type GitCompareRead struct {
	GitAt
	Old       string `json:"old"`
	New       string `json:"new"`
	SinceBase bool   `json:"since_base,omitempty"`
}

// GitCompare is what differs between two commits. Names are untrusted.
type GitCompare struct {
	Old       string           `json:"old"`
	New       string           `json:"new"`
	From      string           `json:"from"`
	SinceBase bool             `json:"since_base,omitempty"`
	Missing   string           `json:"missing,omitempty"`
	Files     []GitCompareFile `json:"files"`
	Total     int              `json:"total,omitempty"`
	Truncated bool             `json:"truncated,omitempty"`
	Added     int              `json:"added,omitempty"`
	Removed   int              `json:"removed,omitempty"`
}

// GitCompareFile is a file that differs. Index holds the kind.
type GitCompareFile struct {
	GitChange
	Added   int  `json:"added,omitempty"`
	Removed int  `json:"removed,omitempty"`
	Binary  bool `json:"binary,omitempty"`
}

// GitCompareDiffRead asks for the diff of a file of GitCompare, from line Offset on.
type GitCompareDiffRead struct {
	GitAt
	From   string `json:"from"`
	New    string `json:"new"`
	Path   string `json:"path"`
	Offset int    `json:"offset,omitempty"`
}
