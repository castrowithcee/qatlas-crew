package api

import "maps"

// MethodFilesUndo takes back a change of files, FilesUndo and FilesUndone. A server without proto.CapFilesUndo lacks
// it.
const MethodFilesUndo = "files.undo"

// What EntryUndone.Status says.
const (
	FileUndone = "undone"
	FileKept   = "kept"
	// FileNoTrash is for a new entry that no trash takes. It stays unless the same undo comes again with Delete.
	FileNoTrash = "no_trash"
)

// FilesUndo takes back what files.create, files.rename, files.move, files.copy, files.trash or git.discard has done on
// this connection. It overwrites nothing and leaves an entry that has changed since. A new entry goes into the trash.
type FilesUndo struct {
	Undo string `json:"undo"`
	// Delete deletes a new entry for good if no trash takes it. Only a person decides that.
	Delete bool `json:"delete,omitempty"`
	// Sudo is needed for a change that was made with it, with a sudo that is open then. Without it that is
	// CodeNoRights, and the change can still be undone.
	Sudo bool `json:"sudo,omitempty"`
}

// FilesUndone says what became of each entry. The change is over once all are undone. Until then it can be undone
// again for the others.
type FilesUndone struct {
	Root    string        `json:"root"`
	Entries []EntryUndone `json:"entries"`
}

// EntryUndone is what became of one entry of the change. Those that a folder took along are not named.
type EntryUndone struct {
	// Path is as the answer to the change gave it, To the path the entry has again.
	Path   string `json:"path"`
	Status string `json:"status"`
	To     string `json:"to,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Replaced says that the change had replaced an entry, which does not come back.
	Replaced bool `json:"replaced,omitempty"`
	// NoRights says that sudo ended before the entry was reached.
	NoRights bool `json:"no_rights,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FileCreated.undo":     "names the change for files.undo, only with the capability files.undo",
		"api.FileRenamed.undo":     "names the change for files.undo, only with the capability files.undo",
		"api.FilesMoved.undo":      "names the change for files.undo, only with the capability files.undo and if an entry was moved",
		"api.FilesUndo.undo":       "change to take back, from an answer on this connection",
		"api.FilesUndo.delete":     "delete a new entry for good if no trash takes it; ask the person first",
		"api.FilesUndone.root":     "folder the paths are relative to",
		"api.FilesUndone.entries":  "one for each entry that was created, renamed, copied, moved or put into the trash by itself and is not undone yet, then the files that a copied or moved folder has replaced",
		"api.EntryUndone.path":     "path the change gave the entry, or the one it had before it went into the trash",
		"api.EntryUndone.status":   "undone, kept, or no_trash for a new entry that stays because no trash takes it",
		"api.EntryUndone.to":       "path the entry has again, none for a new entry, which is gone",
		"api.EntryUndone.reason":   "why the entry stays",
		"api.EntryUndone.replaced": "the change had replaced an entry, which does not come back",
	})
}
