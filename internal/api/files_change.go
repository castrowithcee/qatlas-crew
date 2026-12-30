package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods that change the files of the server's machine. None of them leaves the folder it starts in.
const (
	MethodFilesWrite      = "files.write"       // FilesWrite, FileWritten
	MethodFilesCreate     = "files.create"      // FilesCreate, FileCreated
	MethodFilesRename     = "files.rename"      // FilesRename, FileRenamed
	MethodFilesCount      = "files.count"       // FilesAt, FileCount
	MethodFilesRemove     = "files.remove"      // FilesRemove, FileRemoved
	MethodFilesMove       = "files.move"        // FilesMove, FilesMoved
	MethodFilesRemoveMany = "files.remove.many" // FilesRemoveMany, FilesRemoved
	MethodDraftWrite      = "files.draft.write" // DraftWrite, DraftStored
	MethodDraftRead       = "files.draft.read"  // FilesAt, Draft
	MethodDraftDrop       = "files.draft.drop"  // FilesAt, DraftStored
	MethodFilesEdit       = "files.edit"        // FilesEdit, FileEditing
)

// The line endings of a text: FileContent.EOL.
const (
	EOLLF    = "lf"
	EOLCRLF  = "crlf"
	EOLMixed = "mixed"
)

// What FileWritten.Status says.
const (
	FileSaved   = "saved"
	FileChanged = "changed"
)

// What FileRemoved.Status says.
const (
	FileGone     = "removed"
	FileNotEmpty = "not_empty"
)

// FilesWrite saves the text of a file, if the file still has Revision.
type FilesWrite struct {
	FilesAt
	Text     string `json:"text"`
	Revision string `json:"revision"`
	Encoding string `json:"encoding"`
	EOL      string `json:"eol,omitempty"`
	// Sudo saves with the open sudo of the connection if the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
}

// FileWritten says whether the text was saved.
type FileWritten struct {
	Root   string `json:"root"`
	Status string `json:"status"`
	// Revision of the file now, empty if it is gone.
	Revision string `json:"revision,omitempty"`
}

// FilesCreate makes an empty file or a folder.
type FilesCreate struct {
	FilesAt
	Folder bool `json:"folder,omitempty"`
	// Sudo lets the open sudo of the connection do what the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
}

// FileCreated is a new entry.
type FileCreated struct {
	Root     string `json:"root"`
	Revision string `json:"revision,omitempty"`
	Undo     string `json:"undo,omitempty"` // for FilesUndo.Undo
}

// FilesRename gives an entry another name in its folder.
type FilesRename struct {
	FilesAt
	Name string `json:"name"`
	// Sudo lets the open sudo of the connection do what the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
}

// FileRenamed is the path of the entry now.
type FileRenamed struct {
	Root string `json:"root"`
	Path string `json:"path"`
	Undo string `json:"undo,omitempty"` // for FilesUndo.Undo
}

// FileCount is how much a folder holds, at all depths.
type FileCount struct {
	Root    string `json:"root"`
	Files   int    `json:"files"`
	Folders int    `json:"folders"`
	More    bool   `json:"more,omitempty"`
}

// FilesRemove removes an entry. A folder with entries is removed only with All.
type FilesRemove struct {
	FilesAt
	All bool `json:"all,omitempty"`
	// Sudo lets the open sudo of the connection do what the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
}

// FileRemoved says whether the entry is gone.
type FileRemoved struct {
	Root   string `json:"root"`
	Status string `json:"status"`
}

// What EntryMoved.Status and EntryRemoved.Status say, besides FileNotEmpty and FileGone.
const (
	FileMoved  = "moved"
	FileExists = "exists"
	FileFailed = "failed"
	// FileApart is for an entry on another file system than the folder. It has not moved: files.copy with Move does that.
	// With a server without proto.CapFilesCopy it has to be copied with the methods files.transfer.* and then handed over
	// with files.transfer.finish.
	FileApart = "apart"
)

// FilesMove moves entries into the folder Into. FilesAt.Path is not used.
type FilesMove struct {
	FilesAt
	Paths []string `json:"paths"`
	Into  string   `json:"into,omitempty"`
	// Replace removes what already has the name of an entry. Without it such an entry is reported as exists.
	Replace bool `json:"replace,omitempty"`
	// Sudo lets the open sudo of the connection do what the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
	// Undo names the change of an earlier part of the same action, which then is undone together with this one.
	Undo string `json:"undo,omitempty"`
}

// FilesMoved says what became of each entry, in the order asked for.
type FilesMoved struct {
	Root    string       `json:"root"`
	Entries []EntryMoved `json:"entries"`
	Undo    string       `json:"undo,omitempty"` // for FilesUndo.Undo
}

// EntryMoved is what became of one entry.
type EntryMoved struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	To     string `json:"to,omitempty"`
	Reason string `json:"reason,omitempty"`
	// NoRights says that only the rights are missing, which sudo may give. The same request for these entries with Sudo
	// goes on with them.
	NoRights bool `json:"no_rights,omitempty"`
}

// FilesRemoveMany removes entries. A folder with entries is removed only with All. FilesAt.Path is not used.
type FilesRemoveMany struct {
	FilesAt
	Paths []string `json:"paths"`
	All   bool     `json:"all,omitempty"`
	// Sudo lets the open sudo of the connection do what the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
}

// FilesRemoved says what became of each entry, in the order asked for.
type FilesRemoved struct {
	Root    string         `json:"root"`
	Entries []EntryRemoved `json:"entries"`
}

// EntryRemoved is what became of one entry.
type EntryRemoved struct {
	Path     string `json:"path"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	NoRights bool   `json:"no_rights,omitempty"` // as in EntryMoved
}

// DraftWrite keeps the unsaved text of a file.
type DraftWrite struct {
	FilesAt
	Text     string `json:"text"`
	Revision string `json:"revision"`
	Encoding string `json:"encoding"`
	EOL      string `json:"eol,omitempty"`
}

// DraftStored says whether the server keeps drafts at all.
type DraftStored struct {
	Available bool `json:"available"`
}

// Draft is the unsaved text of a file, if the server has one.
type Draft struct {
	Available bool   `json:"available"`
	Found     bool   `json:"found,omitempty"`
	Text      string `json:"text,omitempty"`
	Revision  string `json:"revision,omitempty"`
	Encoding  string `json:"encoding,omitempty"`
	EOL       string `json:"eol,omitempty"`
	Time      int64  `json:"time,omitempty"` // Unix time in milliseconds
}

// FilesEdit asks to edit a file of the space in the editor of the user.
type FilesEdit struct {
	FilesAt
	Focus bool `json:"focus,omitempty"`
}

// FileEditing says who edits the file.
type FileEditing struct {
	// External says that the settings ask for the external editor. Without it nothing was started.
	External bool `json:"external"`
	// Reason says why the external editor was not started.
	Reason string   `json:"reason,omitempty"`
	Space  state.ID `json:"space,omitempty"`
	Tab    state.ID `json:"tab,omitempty"`
	Pane   state.ID `json:"pane,omitempty"`
}
