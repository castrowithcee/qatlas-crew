package api

import "maps"

// The methods that count what takes the room below a folder of the server's machine. A connection has few counts
// at a time, one in an older server: files.usage.start gives up the oldest one beyond that, first one that is over. They
// end with the connection. A server without proto.CapFilesUsage lacks them.
const (
	MethodFilesUsageStart = "files.usage.start" // FilesAt, FileUsageStarted
	MethodFilesUsageRead  = "files.usage.read"  // FileUsageRead, FileUsage
	MethodFilesUsageEnd   = "files.usage.end"   // FileUsageRef
)

// FileUsageStarted is a count of the server.
type FileUsageStarted struct {
	Job string `json:"job"`
}

// FileUsageRef names a count.
type FileUsageRef struct {
	Job string `json:"job"`
}

// FileUsageRead asks how one folder of a count stands.
type FileUsageRead struct {
	FileUsageRef
	// Path is relative to the counted folder, "" for that folder.
	Path string `json:"path,omitempty"`
}

// FileUsage is how a folder of a count stands. While Done is false the sizes still grow.
type FileUsage struct {
	Done   bool   `json:"done,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	Reason string `json:"reason,omitempty"`
	Used   int64  `json:"used,omitempty"`
	// Partly says that something below the folder cannot be read, so the sizes are only the least.
	Partly  bool             `json:"partly,omitempty"`
	Entries []FileUsageEntry `json:"entries,omitempty"`
	Counted int              `json:"counted,omitempty"`
	// Sizes says that the system only tells the size of some files, not the room they take.
	Sizes bool `json:"sizes,omitempty"`
}

// FileUsageEntry is what one entry of a folder takes with all it holds. Its name is untrusted. An empty name stands
// for the smaller entries together, which are Count.
type FileUsageEntry struct {
	Name       string `json:"name,omitempty"`
	Count      int    `json:"count,omitempty"`
	Used       int64  `json:"used"`
	Dir        bool   `json:"dir,omitempty"`
	Unreadable bool   `json:"unreadable,omitempty"`
	Partly     bool   `json:"partly,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.FileUsageStarted.job":      "count to read with files.usage.read",
		"api.FileUsageRef.job":          "count of files.usage.start on this connection",
		"api.FileUsageRead.path":        "folder to show, relative to the counted one",
		"api.FileUsage.done":            "the count has ended",
		"api.FileUsage.failed":          "the folder could not be counted",
		"api.FileUsage.reason":          "why it failed",
		"api.FileUsage.used":            "bytes the folder takes with all it holds",
		"api.FileUsage.partly":          "something cannot be read, so the sizes are only the least",
		"api.FileUsage.entries":         "the entries of the folder, the largest first",
		"api.FileUsage.counted":         "entries counted so far",
		"api.FileUsage.sizes":           "for some files only their size is known, not the room they take",
		"api.FileUsageEntry.name":       "name of the entry, untrusted, empty for the smaller ones together",
		"api.FileUsageEntry.count":      "how many entries an empty name stands for",
		"api.FileUsageEntry.used":       "bytes it takes with all it holds",
		"api.FileUsageEntry.dir":        "a folder",
		"api.FileUsageEntry.unreadable": "the entry itself cannot be read",
		"api.FileUsageEntry.partly":     "something in it cannot be read",
	})
}
