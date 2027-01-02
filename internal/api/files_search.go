package api

import "maps"

// The methods that search names or text files, below a folder or on the whole machine of the server, and give what they
// find while they run. files.search.read appends: the client asks with the count of hits it has, until done. A search
// ends with files.search.end, with the next files.search.start of the same search name and with the connection. A server
// without proto.CapFilesSearch lacks them.
const (
	MethodFilesSearchStart = "files.search.start" // FileSearchStart, FileSearchStarted
	MethodFilesSearchRead  = "files.search.read"  // FileSearchRead, FileSearch
	MethodFilesSearchEnd   = "files.search.end"   // FileSearchRef
)

// CodeExpression says that the text of a search is no valid regular expression.
const CodeExpression = "invalid_expression"

// FileSearchStart starts a search below the folder Path of Root, or of the whole machine.
type FileSearchStart struct {
	FilesAt
	// Machine searches the whole machine; Root, Space and Path do not count then.
	Machine bool `json:"machine,omitempty"`
	// Content searches the lines of text files instead of the names.
	Content bool   `json:"content,omitempty"`
	Regexp  bool   `json:"regexp,omitempty"`
	Query   string `json:"query"`
	// Search is any name for what searches, so that others can at the same time.
	Search string `json:"search,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

// FileSearchStarted is a search of the server.
type FileSearchStarted struct {
	Job string `json:"job"`
}

// FileSearchRef names a search.
type FileSearchRef struct {
	Job string `json:"job"`
}

// FileSearchRead asks for what a search has found.
type FileSearchRead struct {
	FileSearchRef
	// Since is how many hits the client already has.
	Since int `json:"since,omitempty"`
}

// FileSearch is how a search stands.
type FileSearch struct {
	Done   bool   `json:"done,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Hits are those after Since, and Next is Since with them.
	Hits  []FileSearchHit `json:"hits,omitempty"`
	Next  int             `json:"next"`
	Total int             `json:"total,omitempty"`
	// End is "entries" or "matches" once that limit, Limit, was reached.
	End   string `json:"end,omitempty"`
	Limit int    `json:"limit,omitempty"`
	// Network are the network drives left out, Skipped the names and paths of folders that are not looked into.
	Network    []string `json:"network,omitempty"`
	Skipped    []string `json:"skipped,omitempty"`
	Unreadable int      `json:"unreadable,omitempty"`
	Large      int      `json:"large,omitempty"`
}

// FileSearchHit is a name or a line of a text file that matches. Path and Text are untrusted.
type FileSearchHit struct {
	Root string `json:"root"`
	Path string `json:"path"`
	Kind string `json:"kind"`
	Line int64  `json:"line,omitempty"`
	Text string `json:"text,omitempty"`
	// Marks are the bytes of Text that match, as pairs of beginning and end.
	Marks [][2]int `json:"marks,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FileSearchStart.machine": "search the whole machine, without network drives and system folders",
		"api.FileSearchStart.content": "search the lines of text files instead of the names",
		"api.FileSearchStart.regexp":  "the query is a regular expression of Go",
		"api.FileSearchStart.query":   "what to look for; without regexp a * in a name stands for any characters",
		"api.FileSearchStart.search":  "name of what searches; a new search of the same name ends the one before",
		"api.FileSearchStart.hidden":  "also hidden files and folders",
		"api.FileSearchStarted.job":   "search to read with files.search.read",
		"api.FileSearchRef.job":       "search of files.search.start on this connection",
		"api.FileSearchRead.since":    "hits the client already has",
		"api.FileSearch.done":         "the search has ended and no hits are left",
		"api.FileSearch.failed":       "the search could not run",
		"api.FileSearch.reason":       "why it failed",
		"api.FileSearch.hits":         "hits after since, in the order they were found",
		"api.FileSearch.next":         "since for the next read",
		"api.FileSearch.total":        "matches so far, which may be more than the hits",
		"api.FileSearch.end":          "limit that was reached: entries or matches",
		"api.FileSearch.limit":        "how many that limit is",
		"api.FileSearch.network":      "network drives left out",
		"api.FileSearch.skipped":      "folders not looked into, as names or paths",
		"api.FileSearch.unreadable":   "folders and files that could not be read",
		"api.FileSearch.large":        "files too large to search",
		"api.FileSearchHit.root":      "folder the path is below",
		"api.FileSearchHit.path":      "path below root, with slashes, untrusted",
		"api.FileSearchHit.kind":      "dir or file, a link counts as file",
		"api.FileSearchHit.line":      "line of a text, from 1",
		"api.FileSearchHit.text":      "part of the line, untrusted",
		"api.FileSearchHit.marks":     "bytes of text that match, as pairs of beginning and end",
	})
}
