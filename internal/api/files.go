package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods that read the files of the server's machine. None of them leaves the folder it starts in.
const (
	MethodFilesList  = "files.list"  // FilesList, FileList
	MethodFilesRead  = "files.read"  // FilesRead, FileContent
	MethodFilesFind  = "files.find"  // FilesSearch, FileMatches
	MethodFilesGrep  = "files.grep"  // FilesSearch, FileMatches
	MethodFilesMarks = "files.marks" // FilesMarks, FileMarks
)

// The kinds of a FileEntry.
const (
	FileKindFile  = "file"
	FileKindDir   = "dir"
	FileKindLink  = "link"
	FileKindOther = "other"
)

// What FileContent.Status says.
const (
	FileText     = "text"
	FileBinary   = "binary"
	FileTooLarge = "too_large"
)

// What FileMatches.End says about a search that did not read everything.
const (
	SearchEntries  = "entries"
	SearchTime     = "time"
	SearchMatches  = "matches"
	SearchCanceled = "canceled"
)

// The marks of git, from the weakest to the strongest.
const (
	MarkIgnored  = "ignored"
	MarkStaged   = "staged"
	MarkNew      = "new"
	MarkModified = "modified"
	MarkConflict = "conflict"
)

// FilesAt names a folder or a file below a root. The root is the folder of the space, or of a worktree group or tab
// without a terminal if Space names that, unless Root names another one: that is the only way out of that folder.
// Path is relative to the root, with "/" between the names, and empty for the root itself.
type FilesAt struct {
	Space state.ID `json:"space,omitempty"`
	Root  string   `json:"root,omitempty"`
	Path  string   `json:"path,omitempty"`
}

// FilesList asks for the entries of a folder, from Offset on.
type FilesList struct {
	FilesAt
	Offset   int    `json:"offset,omitempty"`
	Revision string `json:"revision,omitempty"`
	// Sudo lists the folder with the open sudo of the connection if the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
}

// FileList is a part of the entries of a folder, folders first, then by name.
type FileList struct {
	Root      string      `json:"root"`
	Revision  string      `json:"revision"` // of the whole folder
	Unchanged bool        `json:"unchanged,omitempty"`
	Entries   []FileEntry `json:"entries"`
	Total     int         `json:"total,omitempty"`
	Next      int         `json:"next,omitempty"` // offset of the next part, 0 after the last
	Truncated bool        `json:"truncated,omitempty"`
	// Sudo says that only sudo could list the folder.
	Sudo bool `json:"sudo,omitempty"`
	// ReadOnly says that the folder is an archive or lies in one.
	ReadOnly bool `json:"read_only,omitempty"`
}

// FileEntry is one entry of a folder. Names and targets are untrusted.
type FileEntry struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size,omitempty"`
	Modified int64  `json:"modified,omitempty"` // Unix time in milliseconds
	Hidden   bool   `json:"hidden,omitempty"`
	Target   string `json:"target,omitempty"`
	OpenDir  bool   `json:"open_dir,omitempty"`
	Broken   bool   `json:"broken,omitempty"`
	// Owner is empty for the user of the server and where it is not known.
	Owner string `json:"owner,omitempty"`
	// Archive marks a file that can be listed like a folder.
	Archive bool `json:"archive,omitempty"`
}

// FilesRead asks for the content of a file.
type FilesRead struct {
	FilesAt
	Revision string `json:"revision,omitempty"`
	// Sudo reads the file with the open sudo of the connection if the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
}

// FileContent is a file. With Unchanged nothing but Root, Revision and Sudo is set.
type FileContent struct {
	Root      string `json:"root"`
	Revision  string `json:"revision"`
	Unchanged bool   `json:"unchanged,omitempty"`
	Status    string `json:"status,omitempty"`
	Text      string `json:"text,omitempty"`
	Encoding  string `json:"encoding,omitempty"`
	// EOL is one of the EOL constants, empty without a line break.
	EOL      string `json:"eol,omitempty"`
	Size     int64  `json:"size,omitempty"`
	Modified int64  `json:"modified,omitempty"` // Unix time in milliseconds
	// Sudo says that only sudo could read the file. The server keeps no draft of such a text.
	Sudo bool `json:"sudo,omitempty"`
	// Owner is as FileEntry.Owner.
	Owner string `json:"owner,omitempty"`
	// ReadOnly says that the file lies in an archive.
	ReadOnly bool `json:"read_only,omitempty"`
}

// FilesSearch searches below the folder Path, for names or contents. A new search of a connection ends the one
// before it with the same Search, and an empty Query does nothing else.
type FilesSearch struct {
	FilesAt
	Query string `json:"query"`
	// Search is any name for what searches, so that others can at the same time. A server without
	// proto.CapFilesSearches has one search for the connection.
	Search string `json:"search,omitempty"`
	// Ignored also searches what git ignores.
	Ignored bool `json:"ignored,omitempty"`
}

// FileMatches is what a search found.
type FileMatches struct {
	Root    string      `json:"root"`
	Matches []FileMatch `json:"matches"`
	End     string      `json:"end,omitempty"`
	Limit   int         `json:"limit,omitempty"`
}

// FileMatch is one finding. Path is relative to the root, not to the searched folder.
type FileMatch struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Hidden bool   `json:"hidden,omitempty"`
	Mark   string `json:"mark,omitempty"`
	Line   int    `json:"line,omitempty"`
	Text   string `json:"text,omitempty"`
}

// FilesMarks asks git about the entries of a folder. It is a request of its own, so a slow git holds up no list.
type FilesMarks struct {
	FilesAt
	Revision string `json:"revision,omitempty"`
}

// FileMarks are the marks of git by the name of an entry. A folder has the strongest mark of what is in it.
type FileMarks struct {
	Root      string            `json:"root"`
	Revision  string            `json:"revision"`
	Unchanged bool              `json:"unchanged,omitempty"`
	Marks     map[string]string `json:"marks,omitempty"`
	// Ignored says that the folder itself is ignored, with all that is in it.
	Ignored   bool `json:"ignored,omitempty"`
	Truncated bool `json:"truncated,omitempty"`
}
