package api

import "maps"

// The methods for the trash of the user on the server's machine. A server without proto.CapFilesTrash lacks them.
const (
	MethodFilesTrash   = "files.trash"         // FilesTrash, FilesTrashed
	MethodTrashList    = "files.trash.list"    // TrashList, Trash
	MethodTrashRestore = "files.trash.restore" // TrashRestore, TrashOutcome
	MethodTrashErase   = "files.trash.erase"   // TrashErase, TrashErased
)

// What EntryTrashed.Status and TrashOutcome.Status say, besides FileNoTrash, FileFailed, FileGone and FileKept.
const (
	FileTrashed  = "trashed"
	FileRestored = "restored"
)

// FilesTrash puts entries into the trash. FilesAt.Path is not used.
type FilesTrash struct {
	FilesAt
	Paths []string `json:"paths"`
	// Sudo is as in FilesMove. What it moves goes into the trash of root.
	Sudo bool `json:"sudo,omitempty"`
	// Undo names the change of an earlier part of the same action, which then is undone together with this one.
	Undo string `json:"undo,omitempty"`
}

// FilesTrashed says what became of each entry, in the order asked for.
type FilesTrashed struct {
	Root    string         `json:"root"`
	Entries []EntryTrashed `json:"entries"`
	Undo    string         `json:"undo,omitempty"` // for FilesUndo.Undo
}

// EntryTrashed is what became of one entry.
type EntryTrashed struct {
	Path     string `json:"path"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	NoRights bool   `json:"no_rights,omitempty"` // as in EntryMoved
}

// TrashList asks for what the trash holds, the newest first, from Offset on.
type TrashList struct {
	Offset int `json:"offset,omitempty"`
	// Sudo also lists the trash of root, with the open sudo of the connection.
	Sudo bool `json:"sudo,omitempty"`
}

// Trash is a part of what the trash holds. Next is the offset of the following part, 0 for none.
type Trash struct {
	Entries []TrashEntry `json:"entries"`
	Total   int          `json:"total"`
	Next    int          `json:"next,omitempty"`
}

// TrashEntry is an entry of the trash. Name and From may have been written by somebody else, such as on a disk that was
// lent.
type TrashEntry struct {
	TrashEntryAt
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Deleted int64  `json:"deleted,omitempty"` // Unix time in milliseconds
}

// TrashEntryAt names an entry of the trash as it was listed. If it is another one by now, or came from another place,
// nothing happens to it.
type TrashEntryAt struct {
	ID   string `json:"id"`
	From string `json:"from,omitempty"`
	// Root says that the entry lies in the trash of root, which only a request with Sudo reaches.
	Root bool `json:"root,omitempty"`
}

// TrashRestore puts an entry of the trash back to where it was.
type TrashRestore struct {
	TrashEntryAt
	Sudo bool `json:"sudo,omitempty"`
}

// TrashErase deletes entries of the trash for good. Only a person decides that.
type TrashErase struct {
	Entries []TrashEntryAt `json:"entries"`
	Sudo    bool           `json:"sudo,omitempty"`
}

// TrashErased says what became of each entry, in the order asked for.
type TrashErased struct {
	Entries []TrashOutcome `json:"entries"`
}

// TrashOutcome is what became of an entry of the trash.
type TrashOutcome struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	// Beside is where a restored file is if another file has its old place.
	Beside string `json:"beside,omitempty"`
	// NoRights says that the entry lies in the trash of root and that sudo is missing or has ended.
	NoRights bool `json:"no_rights,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FilesTrash.paths":     "entries to put into the trash, relative to the root",
		"api.FilesTrashed.root":    "folder the paths are relative to",
		"api.FilesTrashed.entries": "one for each path",
		"api.FilesTrashed.undo":    "names the change for files.undo, only with the capability files.undo and if an entry went",
		"api.EntryTrashed.path":    "path as asked for",
		"api.EntryTrashed.status":  "trashed, failed, or no_trash for an entry that stays because no trash takes it",
		"api.EntryTrashed.reason":  "why the entry stays",
		"api.TrashList.offset":     "entries to leave out at the start",
		"api.Trash.entries":        "the newest first",
		"api.Trash.total":          "how many entries the trash holds",
		"api.Trash.next":           "offset of the following part",
		"api.TrashEntry.name":      "name the entry had",
		"api.TrashEntry.kind":      "file, dir, link or other",
		"api.TrashEntry.deleted":   "when it was deleted, Unix time in milliseconds",
		"api.TrashEntryAt.id":      "names the entry until it changes, from files.trash.list",
		"api.TrashEntryAt.from":    "where it was, as files.trash.list gave it",
		"api.TrashErase.entries":   "entries to delete for good, as files.trash.list gave them; ask the person first",
		"api.TrashErased.entries":  "one for each entry",
		"api.TrashOutcome.status":  "restored, removed, or kept for an entry that stays in the trash",
		"api.TrashOutcome.reason":  "why the entry stays in the trash",
		"api.TrashOutcome.beside":  "path of a restored file beside its old place, only if another file is there",
	})
}
