package api

// Methods that pack and unpack archives on the server's machine. files.pack, files.unpack and files.pack.download
// start a job, which files.job.read follows and files.job.end stops. A job goes on when its connection ends, but a
// download is bound to it: its archive lies in a private folder and is gone with files.job.end, with the connection
// or with the server. files.copy, files.permissions.set and files.security.set start such a job too, see there.
const (
	MethodFilesPack         = "files.pack"          // FilesPack, FileJobStarted
	MethodFilesUnpack       = "files.unpack"        // FilesAt, FileJobStarted
	MethodFilesPackDownload = "files.pack.download" // FilesPack, FileJobStarted
	MethodFilesJobRead      = "files.job.read"      // FileJobRef, FileJob
	MethodFilesJobEnd       = "files.job.end"       // FileJobRef
)

// The formats of an archive to be made.
const (
	ArchiveZip   = "zip"
	ArchiveTarGz = "tar.gz"
)

// FilesPack packs entries of the folder FilesAt.Path into one archive.
type FilesPack struct {
	FilesAt
	Names []string `json:"names"`
	// Name of the archive, with or without the ending of the format.
	Name string `json:"name"`
	// Format is one of the Archive constants. A download is always a zip file, which is also what an empty one means.
	Format string `json:"format,omitempty"`
}

// FileJobStarted is a job of the server.
type FileJobStarted struct {
	Job string `json:"job"`
}

// FileJobRef names a job.
type FileJobRef struct {
	Job string `json:"job"`
}

// FileJob is how a job stands. Root and Path are set once it succeeded, and at every end of files.copy the Root.
type FileJob struct {
	Done   bool   `json:"done,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Entry is the one in work.
	Entry      string `json:"entry,omitempty"`
	Files      int    `json:"files,omitempty"`
	TotalFiles int    `json:"total_files,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	TotalBytes int64  `json:"total_bytes,omitempty"`
	// Root and Path name the new archive or folder. For a download Root is the private folder of the archive.
	Root string `json:"root,omitempty"`
	Path string `json:"path,omitempty"`
	// Left stayed out of the archive or the folder, Unread could not be read, so no archive was made. Both hold
	// only the first ones.
	Left        []FileLeft `json:"left,omitempty"`
	LeftCount   int        `json:"left_count,omitempty"`
	Unread      []FileLeft `json:"unread,omitempty"`
	UnreadCount int        `json:"unread_count,omitempty"`
	// Leftover says that a temporary folder could not be removed.
	Leftover bool `json:"leftover,omitempty"`
	// Entries and Undo are for files.copy at its end. There is one entry for each path, in the order asked for.
	Entries []EntryCopied `json:"entries,omitempty"`
	Undo    string        `json:"undo,omitempty"` // for FilesUndo.Undo
	// NoRights is for files.permissions.set and files.copy: some entries need more rights, which sudo may give.
	NoRights bool `json:"no_rights,omitempty"`
}

// FileLeft is an entry that stayed out. Its name is untrusted.
type FileLeft struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}
