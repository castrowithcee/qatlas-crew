package api

import "maps"

// MethodFilesRenameMany gives several entries other names, FilesRenameMany and FilesRenamed. A server without
// proto.CapFilesRenameMany lacks it.
const MethodFilesRenameMany = "files.rename.many"

// FileDoneRenaming is what EntryRenamed.Status says of an entry with its new name, besides FileFailed.
const FileDoneRenaming = "renamed"

// FilesRenameMany gives entries other names in their folders, also where they swap them. All names are checked before
// anything changes, and nothing is replaced. FilesAt.Path is not used.
type FilesRenameMany struct {
	FilesAt
	Entries []EntryName `json:"entries"`
	// Sudo lets the open sudo of the connection do what the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
	// Undo names the change of an earlier part of the same action, which then is undone together with this one.
	Undo string `json:"undo,omitempty"`
}

// EntryName is the name an entry gets.
type EntryName struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// FilesRenamed says what became of each entry, in the order asked for.
type FilesRenamed struct {
	Root    string         `json:"root"`
	Entries []EntryRenamed `json:"entries"`
	Undo    string         `json:"undo,omitempty"` // for FilesUndo.Undo
}

// EntryRenamed is what became of one entry.
type EntryRenamed struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	// To is where the entry is now, also after a failure.
	To     string `json:"to"`
	Reason string `json:"reason,omitempty"`
	// NoRights is as in EntryMoved. The entries are asked for by To then.
	NoRights bool `json:"no_rights,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FilesRenameMany.entries": "entries and the names they get",
		"api.EntryName.path":          "entry relative to the root",
		"api.EntryName.name":          "name it gets in its folder",
		"api.FilesRenamed.root":       "folder the paths are relative to",
		"api.FilesRenamed.entries":    "one for each entry",
		"api.FilesRenamed.undo":       "names the change for files.undo, only with the capability files.undo and if a name changed",
		"api.EntryRenamed.path":       "path as asked for",
		"api.EntryRenamed.status":     "renamed or failed",
		"api.EntryRenamed.to":         "path of the entry now, also after a failure",
		"api.EntryRenamed.reason":     "why the entry does not have the new name",
	})
}
