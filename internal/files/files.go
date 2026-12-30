// Package files reads and changes the files below one folder: it lists folders, reads and saves text files,
// searches names and contents, and creates, renames and removes entries. Nothing it does leads out of that
// folder, not by "..", not by a link, and it opens nothing but folders and regular files. Paths are relative to
// the folder, with "/" between the names.
package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	// ErrOutside refuses a path that could lead out of the folder.
	ErrOutside = errors.New("the path leaves the folder")
	// ErrKind refuses to open what is not a folder or not a regular file, as asked.
	ErrKind = errors.New("not the kind of entry that was asked for")
)

// Tree is one folder and everything below it.
type Tree struct {
	root *os.Root
	dir  string // absolute path of the folder, for Access
	// change is what the last Create, Rename, Move or Trash did.
	change *Change
}

// Open opens the folder dir, an absolute path.
func Open(dir string) (*Tree, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrKind
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Tree{root: root, dir: dir}, nil
}

// Close releases the folder.
func (t *Tree) Close() error { return t.root.Close() }

// Check returns rel as a name the system can use below the folder, "." for the folder itself.
func Check(rel string) (string, error) {
	if rel == "" {
		return ".", nil
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0) {
			return "", ErrOutside
		}
		// Drives, streams, device names and names Windows would silently change.
		if runtime.GOOS == "windows" && (strings.ContainsAny(part, `\:`) || strings.HasSuffix(part, ".") ||
			strings.HasSuffix(part, " ") || !filepath.IsLocal(part)) {
			return "", ErrOutside
		}
	}
	return rel, nil
}

// open opens a folder or a regular file. It looks before it opens, because opening a pipe or a device can block.
func (t *Tree) open(rel string, dir bool) (*os.File, fs.FileInfo, error) {
	name, err := Check(rel)
	if err != nil {
		return nil, nil, err
	}
	fits := func(i fs.FileInfo) bool { return dir && i.IsDir() || !dir && i.Mode().IsRegular() }
	info, err := t.root.Stat(name)
	if err != nil {
		return nil, nil, err
	}
	if !fits(info) {
		return nil, nil, ErrKind
	}
	f, err := t.root.OpenFile(name, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, nil, err
	}
	if info, err = f.Stat(); err != nil || !fits(info) {
		_ = f.Close()
		return nil, nil, errors.Join(ErrKind, err)
	}
	return f, info, nil
}

// Readable is nil if Read could open the file rel.
func (t *Tree) Readable(rel string) error {
	f, _, err := t.open(rel, false)
	if err == nil {
		_ = f.Close()
	}
	return err
}

// join puts a name below rel.
func join(rel, name string) string {
	if rel == "" {
		return name
	}
	return rel + "/" + name
}
