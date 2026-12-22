package api

// MethodDirList lists the folders in a folder of the server's machine.
const MethodDirList = "dir.list" // DirList, Dirs

// DirDrives is the Path that lists the drives on Windows. Elsewhere it is the
// root folder.
const DirDrives = "/"

// DirList names the folder to list, absolute, or empty for the home folder.
type DirList struct {
	Path string `json:"path,omitempty"`
}

// Dirs are the folders in a folder, sorted by name. All paths are those of the
// server's machine, so a client never puts one together. Names are untrusted.
type Dirs struct {
	Path   string `json:"path"`             // the folder that was listed
	Parent string `json:"parent,omitempty"` // empty at the top
	Repo   bool   `json:"repo,omitempty"`   // Path is the root of a git working tree
	Dirs   []Dir  `json:"dirs"`
	// Truncated says that there are more folders than Dirs holds.
	Truncated bool `json:"truncated,omitempty"`
}

// Dir is one folder.
type Dir struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Repo bool   `json:"repo,omitempty"` // root of a git working tree
}
