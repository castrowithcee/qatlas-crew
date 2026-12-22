package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Stamp describes the index of the working tree root and the files of changes. It tells apart what Status does not:
// another content of a file that is already listed as changed.
func Stamp(root string, changes []Change) string {
	var b strings.Builder
	note := func(path string) {
		if info, err := os.Lstat(path); err == nil {
			fmt.Fprintf(&b, "%d %d %d", info.Size(), info.ModTime().UnixNano(), info.Mode())
		}
		b.WriteByte('\n')
	}
	own, _ := gitDirs(root)
	note(filepath.Join(own, "index"))
	for _, c := range changes {
		note(filepath.Join(root, filepath.FromSlash(c.Path)))
	}
	return b.String()
}
