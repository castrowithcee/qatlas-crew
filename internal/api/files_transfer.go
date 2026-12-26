package api

import "maps"

// Methods that copy files and folders to or from another machine, in parts and many at a time. The client carries
// them between two servers with proto.CapTransfer, on a connection of their own: on that of the interface they would
// hold up keys and screens. Nothing here uses the rights of root.
//
// The source is listed with files.transfer.list and read with files.transfer.read. At the target
// files.transfer.check tells which names are taken. files.transfer.put makes folders, links and small files as a
// whole and opens the larger ones, whose content then comes with files.transfer.part, in any order. A file gets its
// name only with files.transfer.end, and is gone if the connection ends before.
//
// Entries also move to another file system of the same machine this way. Their content then stays there: the new
// entries name a Source to read it from. files.transfer.finish removes the originals afterwards.
const (
	MethodTransferList  = "files.transfer.list"  // TransferList, TransferListed
	MethodTransferRead  = "files.transfer.read"  // TransferRead, TransferContents
	MethodTransferCheck = "files.transfer.check" // TransferCheck, TransferNames
	MethodTransferPut   = "files.transfer.put"   // TransferPut, TransferOutcomes
	MethodTransferPart  = "files.transfer.part"  // TransferPart, TransferOutcome
	MethodTransferEnd   = "files.transfer.end"   // TransferEnd, TransferOutcome

	MethodTransferFinish = "files.transfer.finish" // TransferFinish, TransferOutcomes
)

// The bounds of one request.
const (
	// MaxTransferPart is how much content it carries, over all its files.
	MaxTransferPart = 256 << 10
	// MaxTransferOwn is the size of a part that the machine reads from its own files.
	MaxTransferOwn = 8 << 20
	// MaxTransferEntries is how many entries it names.
	MaxTransferEntries = 1000
)

// What TransferData.Status and TransferOutcome.Status say.
const (
	TransferDone    = "done"
	TransferOpen    = "open"    // the content has to follow
	TransferExists  = "exists"  // the name is taken, nothing was replaced
	TransferChanged = "changed" // the file is not the one that was listed
	TransferFailed  = "failed"
)

// TransferList asks for the entries Paths and all that is below them. FilesAt.Path is not used.
type TransferList struct {
	FilesAt
	Paths []string `json:"paths"`
	// Cursor is that of the part before.
	Cursor []byte `json:"cursor,omitempty"`
}

// TransferListed is a part of the entries, each folder before what it holds. Links are not followed.
type TransferListed struct {
	Root    string          `json:"root"`
	Entries []TransferEntry `json:"entries"`
	Cursor  []byte          `json:"cursor,omitempty"` // of the next part, none after the last
}

// TransferEntry is an entry to copy. Everything about it is untrusted.
type TransferEntry struct {
	Index    int    `json:"index"`          // of the one of Paths it belongs to
	Path     string `json:"path,omitempty"` // below that one, empty for itself
	Kind     string `json:"kind"`
	Size     int64  `json:"size,omitempty"`
	Revision string `json:"revision,omitempty"`
	Modified int64  `json:"modified,omitempty"` // Unix time in nanoseconds
	Mode     uint32 `json:"mode,omitempty"`     // permissions as on Unix
	Target   string `json:"target,omitempty"`
	// Reason says why the entry, or what the folder holds, cannot be copied.
	Reason string `json:"reason,omitempty"`
}

// TransferRead reads parts of files. FilesAt.Path is not used.
type TransferRead struct {
	FilesAt
	Parts []TransferWanted `json:"parts"`
}

// TransferWanted is a part of a file that was listed with Revision.
type TransferWanted struct {
	Path     string `json:"path"`
	Revision string `json:"revision"`
	Offset   int64  `json:"offset,omitempty"`
	Size     int    `json:"size,omitempty"`
}

// TransferContents holds the parts in the order asked for.
type TransferContents struct {
	Parts []TransferData `json:"parts"`
}

// TransferData is one part.
type TransferData struct {
	Status string `json:"status"`
	Data   []byte `json:"data,omitempty"`
	// Zeros says that all bytes of the part are zero. They are left out.
	Zeros  bool   `json:"zeros,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// TransferCheck asks what has one of Names in the folder of FilesAt.
type TransferCheck struct {
	FilesAt
	Names []string `json:"names"`
}

// TransferNames says it for each name, in the order asked for.
type TransferNames struct {
	Root  string         `json:"root"`
	Names []TransferName `json:"names"`
}

// TransferName is one name.
type TransferName struct {
	Kind string `json:"kind,omitempty"` // of what has the name, empty if it is free
	Free string `json:"free,omitempty"` // another name that is free, no two the same
}

// TransferPut makes entries below the folder of FilesAt, in their order.
type TransferPut struct {
	FilesAt
	Entries []TransferNew `json:"entries"`
}

// TransferNew is a new entry.
type TransferNew struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size,omitempty"`
	Modified int64  `json:"modified,omitempty"` // Unix time in nanoseconds
	Mode     uint32 `json:"mode,omitempty"`
	Target   string `json:"target,omitempty"`
	// Data is the whole content of a file, or none to send it in parts.
	Data []byte `json:"data,omitempty"`
	// Zeros says that all bytes of the file are zero, and are left out.
	Zeros bool `json:"zeros,omitempty"`
	// Source is a file of this machine with the content, instead of Data. One larger than MaxTransferPart is opened, and
	// its parts name only their size.
	Source *TransferSource `json:"source,omitempty"`
	// Replace takes the place of a file or a link. Folders are joined, never replaced.
	Replace bool `json:"replace,omitempty"`
	// Again counts an entry as done that an earlier try has made.
	Again bool `json:"again,omitempty"`
	// Stamp sets the time of a folder that is there, and with Mode takes from its owner what that does not allow.
	Stamp bool `json:"stamp,omitempty"`
}

// TransferSource is a file that was listed with Revision.
type TransferSource struct {
	Path     string `json:"path"` // below the root
	Revision string `json:"revision"`
	// Former is the TransferOutcome.Copy of an earlier try. That copy is replaced if nobody has changed it.
	Former string `json:"former,omitempty"`
}

// TransferOutcomes says what became of each entry, in the order asked for.
type TransferOutcomes struct {
	Entries []TransferOutcome `json:"entries"`
}

// TransferOutcome is what became of one entry or part.
type TransferOutcome struct {
	Status string `json:"status"`
	Upload uint64 `json:"upload,omitempty"` // with TransferOpen
	Made   bool   `json:"made,omitempty"`   // the folder is new
	Copy   string `json:"copy,omitempty"`   // tells a new file from all others
	Reason string `json:"reason,omitempty"`
}

// TransferPart is a part of the file that files.transfer.put opened on the same connection. If it cannot be written
// the file is given up.
type TransferPart struct {
	Upload uint64 `json:"upload"`
	Offset int64  `json:"offset,omitempty"`
	Data   []byte `json:"data,omitempty"`
	// Zeros is the size of a part whose bytes are all zero, instead of Data.
	Zeros int64 `json:"zeros,omitempty"`
	// Size is that of a part to read from the Source of the file, instead of Data.
	Size int64 `json:"size,omitempty"`
}

// TransferEnd gives a file of which everything has arrived its name.
type TransferEnd struct {
	Upload uint64 `json:"upload"`
	// Discard gives the file up instead.
	Discard bool `json:"discard,omitempty"`
}

// TransferFinish removes the originals of entries that were copied into the folder of FilesAt, to end a move. What a
// folder holds comes before the folder.
type TransferFinish struct {
	FilesAt
	Entries []TransferMoved `json:"entries"`
}

// TransferMoved is an entry that was copied as it was listed. If it is no longer that, or its copy is not whole, it is
// kept.
type TransferMoved struct {
	Path     string `json:"path"` // below the root
	To       string `json:"to"`   // below the folder
	Kind     string `json:"kind"`
	Revision string `json:"revision,omitempty"`
	Target   string `json:"target,omitempty"`
	// Made says that the copy of a folder is new and gets the rights of the original.
	Made bool `json:"made,omitempty"`
}

func init() {
	kinds := []string{FileKindFile, FileKindDir, FileKindLink}
	maps.Copy(values, map[string][]string{
		"api.TransferEntry.kind":     fileKinds,
		"api.TransferName.kind":      fileKinds,
		"api.TransferNew.kind":       kinds,
		"api.TransferMoved.kind":     kinds,
		"api.TransferData.status":    {TransferDone, TransferChanged, TransferFailed},
		"api.TransferOutcome.status": {TransferDone, TransferOpen, TransferExists, TransferChanged, TransferFailed},
	})
	maps.Copy(fieldDocs, transferDocs)
}

var transferDocs = map[string]string{
	"api.TransferList.paths":       "paths of the entries below the root",
	"api.TransferList.cursor":      "cursor of the part before, none for the first",
	"api.TransferListed.root":      "folder the paths are relative to",
	"api.TransferListed.entries":   "each folder before what it holds",
	"api.TransferListed.cursor":    "asks for the next part, none after the last",
	"api.TransferEntry.index":      "which of the paths asked for it belongs to, from 0",
	"api.TransferEntry.path":       "path below that one, empty for itself, untrusted",
	"api.TransferEntry.kind":       "file, dir, link or other, which cannot be copied",
	"api.TransferEntry.size":       "bytes of a file",
	"api.TransferEntry.revision":   "changes with the file, needed to read it",
	"api.TransferEntry.modified":   "last change, Unix time in nanoseconds",
	"api.TransferEntry.mode":       "permissions as on Unix",
	"api.TransferEntry.target":     "where a link points, untrusted",
	"api.TransferEntry.reason":     "why the entry, or what the folder holds, cannot be copied",
	"api.TransferRead.parts":       "parts to read, 256 KiB in all at most",
	"api.TransferWanted.path":      "path of the file below the root",
	"api.TransferWanted.revision":  "revision of the file as listed",
	"api.TransferWanted.offset":    "where the part starts",
	"api.TransferWanted.size":      "bytes to read",
	"api.TransferContents.parts":   "one for each part, in the order asked for",
	"api.TransferData.status":      "done, changed if the file is not the one that was listed, or failed",
	"api.TransferData.data":        "bytes of the part, base64, untrusted",
	"api.TransferData.zeros":       "all bytes are zero and left out",
	"api.TransferData.reason":      "why it failed",
	"api.TransferCheck.names":      "names to look for in the folder",
	"api.TransferNames.root":       "folder the path is relative to",
	"api.TransferNames.names":      "one for each name, in the order asked for",
	"api.TransferName.kind":        "kind of the entry that has the name, none if it is free",
	"api.TransferName.free":        "another name that is free, none for a name that cannot be used",
	"api.TransferPut.entries":      "entries to make, in this order",
	"api.TransferNew.path":         "path below the folder, through real folders only",
	"api.TransferNew.kind":         "file, dir or link",
	"api.TransferNew.size":         "bytes of a file",
	"api.TransferNew.modified":     "last change to set, Unix time in nanoseconds",
	"api.TransferNew.mode":         "permissions of a new entry, a replaced file keeps its own",
	"api.TransferNew.target":       "where a link points",
	"api.TransferNew.data":         "whole content of a file, base64, or none to send it in parts",
	"api.TransferNew.zeros":        "all bytes of the file are zero and left out",
	"api.TransferNew.source":       "file of this machine with the content, instead of data",
	"api.TransferNew.replace":      "take the place of a file or a link, a folder is never replaced",
	"api.TransferNew.again":        "count an entry as done that an earlier try has made",
	"api.TransferNew.stamp":        "only set the last change of a folder that is there",
	"api.TransferSource.path":      "path of the file below the root",
	"api.TransferSource.revision":  "revision of the file as listed",
	"api.TransferSource.former":    "copy of an earlier try, which is replaced if nobody has changed it",
	"api.TransferOutcomes.entries": "one for each entry, in the order asked for",
	"api.TransferOutcome.status":   "done, open if the content has to follow, exists, changed if the original or its copy is no longer what was copied, or failed",
	"api.TransferOutcome.upload":   "names the opened file on this connection",
	"api.TransferOutcome.made":     "the folder is new",
	"api.TransferOutcome.copy":     "tells a new file from all others, to name it as the former one of a source",
	"api.TransferOutcome.reason":   "why it failed",
	"api.TransferPart.upload":      "file as opened on this connection",
	"api.TransferPart.offset":      "where the part starts",
	"api.TransferPart.data":        "bytes of the part, base64, 256 KiB at most",
	"api.TransferPart.zeros":       "size of a part whose bytes are all zero, instead of data",
	"api.TransferPart.size":        "size of a part to read from the source of the file, instead of data, 8 MiB at most",
	"api.TransferFinish.entries":   "copied entries, what a folder holds before the folder",
	"api.TransferMoved.path":       "path of the original below the root",
	"api.TransferMoved.to":         "path of the copy below the folder",
	"api.TransferMoved.kind":       "file, dir or link",
	"api.TransferMoved.revision":   "revision of the file as listed",
	"api.TransferMoved.target":     "where the link points, as listed",
	"api.TransferMoved.made":       "the copy of the folder is new and gets the rights of the original",
	"api.TransferEnd.upload":       "file as opened on this connection",
	"api.TransferEnd.discard":      "give the file up",
}
