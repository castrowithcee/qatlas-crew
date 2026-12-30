package api

import "maps"

// MethodFilesCopy copies entries within the machine of the server, or moves them to another file system of it, FilesCopy
// and FilesCopying. It starts a job, which files.job.read follows and files.job.end stops. Only the connection that
// started it knows the job, which ends with it and leaves no half file. MethodFilesJobAgain lets an ended one do what it
// has left out. A server without proto.CapFilesCopy lacks both.
const (
	MethodFilesCopy     = "files.copy"
	MethodFilesJobAgain = "files.job.again" // FileJobAgain
)

// MaxCopyEntries is how many paths one FilesCopy names.
const MaxCopyEntries = 5000

// What FilesCopy.Taken says.
const (
	CopyKeepBoth = "both"
	CopyReplace  = "replace"
	CopySkip     = "skip"
)

// What EntryCopied.Status says, besides FileMoved and FileFailed.
const (
	FileCopied  = "copied"
	FileSkipped = "skipped"
)

// FilesCopy copies entries into the folder FilesAt.Path. A copy beside its original gets a number.
type FilesCopy struct {
	FilesAt
	// From is the root that Paths are below. Its own path is not used.
	From  FilesAt  `json:"from"`
	Paths []string `json:"paths"`
	// Move removes each original once its copy is complete. From has to be the root of FilesAt then.
	Move bool `json:"move,omitempty"`
	// Taken says what to do with the names Names, one of the Copy constants. Empty, nothing begins if names are taken,
	// and the answer names them. What gets in the way later is never replaced.
	Taken string   `json:"taken,omitempty"`
	Names []string `json:"names,omitempty"`
	// Sudo lets the open sudo of the connection do what the user of the server may not.
	Sudo bool `json:"sudo,omitempty"`
}

// FileJobAgain names a job that goes on with what it left out. FileJob.NoRights says that Sudo may help with that.
type FileJobAgain struct {
	Job  string `json:"job"`
	Sudo bool   `json:"sudo,omitempty"`
}

// FilesCopying is the job, or the names to decide about first.
type FilesCopying struct {
	Job   string      `json:"job,omitempty"`
	Taken []CopyTaken `json:"taken,omitempty"`
}

// CopyTaken is a name that something in the folder has already.
type CopyTaken struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// EntryCopied is what became of one path.
type EntryCopied struct {
	Status string `json:"status"`
	// Name is its name in the folder, also if only a part of it is there. It is empty if nothing is, or if a folder of
	// the same call took the entry along.
	Name string `json:"name,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FilesCopy.from":     "root the paths are below, which may be another one than that of the folder",
		"api.FilesCopy.paths":    "paths of the entries, 5000 at most; a folder goes with all it holds, a link as a link",
		"api.FilesCopy.move":     "remove each original once its copy is complete, only below the same root",
		"api.FilesCopy.taken":    "what to do with the names given: both, replace or skip; without it taken names come back first",
		"api.FilesCopy.names":    "taken names that the person was asked about, no other one is replaced",
		"api.FilesCopying.job":   "job to read with files.job.read, none if names are taken",
		"api.FilesCopying.taken": "names that are taken, nothing has begun",
		"api.CopyTaken.name":     "name in the folder, untrusted",
		"api.CopyTaken.kind":     "file, dir, link or other",
		"api.FileJob.entries":    "of files.copy: what became of each path, in the order asked for",
		"api.FileJob.undo":       "of files.copy: names the change for files.undo, only with the capability files.undo",
		"api.EntryCopied.status": "copied, moved, skipped or failed",
		"api.EntryCopied.name":   "name in the folder, none if nothing is there or a folder took it along",
	})
}
