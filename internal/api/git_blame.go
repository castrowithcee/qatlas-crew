package api

import "maps"

// The methods that tell who changed each line of a file, see proto.CapGitBlame.
const (
	MethodGitBlame     = "git.blame"      // GitBlameRead, GitBlame
	MethodGitBlameText = "git.blame.text" // GitBlameRead, GitBlameText
)

// MaxBlameLines is how many lines of a file a blame covers.
const MaxBlameLines = 20000

// GitBlameRead names a file of a folder, and with Commit the version of it at that commit, which has the name Name in
// the repository. The folder of the file has to be in a repository.
type GitBlameRead struct {
	FilesAt
	Commit string `json:"commit,omitempty"`
	Name   string `json:"name,omitempty"`
	// Reader tells the views of one connection apart. A request ends the one before it of the same view for the same
	// version, and with Stop it does nothing else.
	Reader int  `json:"reader,omitempty"`
	Stop   bool `json:"stop,omitempty"`
}

// GitBlame is who changed the lines of a file last. Names and subjects are untrusted.
type GitBlame struct {
	// Repo is the repository as git.repos names it for the folder of the request, Name the file in it.
	Repo    string           `json:"repo,omitempty"`
	Name    string           `json:"name,omitempty"`
	Commits []GitBlameCommit `json:"commits,omitempty"`
	// Lines has for each line the position of its commit in Commits.
	Lines []int `json:"lines,omitempty"`
	// Cut says that the file has further lines, Shallow that the clone lacks the older part of its history.
	Cut     bool `json:"cut,omitempty"`
	Shallow bool `json:"shallow,omitempty"`
	// NotTracked says that no commit holds the file.
	NotTracked bool `json:"not_tracked,omitempty"`
}

// GitBlameCommit is a commit that changed lines last.
type GitBlameCommit struct {
	// ID is all zeros for lines that are not committed.
	ID      string `json:"id"`
	Author  string `json:"author,omitempty"`
	When    int64  `json:"when,omitempty"`
	Subject string `json:"subject,omitempty"`
	// Previous is the commit before it, and PreviousName the name of the file there. Both are unset for the first version.
	Previous     string `json:"previous,omitempty"`
	PreviousName string `json:"previous_name,omitempty"`
	// Boundary says that the history ends at this commit.
	Boundary bool `json:"boundary,omitempty"`
}

// GitBlameText is the text of a file at a commit.
type GitBlameText struct {
	Text   string `json:"text,omitempty"`
	Binary bool   `json:"binary,omitempty"`
	// Cut says that the file is larger than what came.
	Cut bool `json:"cut,omitempty"`
}

func init() { maps.Copy(fieldDocs, gitBlameDocs) }

var gitBlameDocs = map[string]string{
	"api.GitBlameRead.commit": "commit whose version of the file to read, else the working tree",
	"api.GitBlameRead.name":   "path of the file in the repository at that commit",
	"api.GitBlameRead.reader": "tells the views of one connection apart, each has one reading of a version at a time",
	"api.GitBlameRead.stop":   "end the reading of the same version and view and do nothing else",

	"api.GitBlame.repo":        "repository as git.repos names it for the folder",
	"api.GitBlame.name":        "path of the file in the repository",
	"api.GitBlame.commits":     "the commits the lines come from",
	"api.GitBlame.lines":       "for each line the position of its commit in commits",
	"api.GitBlame.cut":         "the file has further lines",
	"api.GitBlame.shallow":     "the clone lacks the older part of its history",
	"api.GitBlame.not_tracked": "no commit holds the file",

	"api.GitBlameCommit.id":            "the commit, all zeros for lines not committed",
	"api.GitBlameCommit.author":        "who wrote it, untrusted",
	"api.GitBlameCommit.when":          "when, in milliseconds since 1970",
	"api.GitBlameCommit.subject":       "first line of its message, untrusted",
	"api.GitBlameCommit.previous":      "the commit before it, unset for the first version of the file",
	"api.GitBlameCommit.previous_name": "name of the file there, untrusted",
	"api.GitBlameCommit.boundary":      "the history ends at this commit",

	"api.GitBlameText.text":   "the text, untrusted",
	"api.GitBlameText.binary": "the file is binary",
	"api.GitBlameText.cut":    "the file is larger than what came",
}
