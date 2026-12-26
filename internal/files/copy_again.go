package files

import (
	"bytes"
	"io/fs"
	"strconv"
	"strings"
	"time"
)

// Original is a file that is copied within the machine, which can be compared with what has the name.
type Original struct {
	Tree           *Tree
	Path, Revision string
	// Former is the revision that an earlier try has copied. That copy is replaced if nobody has changed it.
	Former string
}

// present reports whether an earlier try has made the file of a, which old describes.
func (t *Tree) present(name string, old fs.FileInfo, a Arrival) bool {
	if !old.Mode().IsRegular() || old.Size() != a.Size || !sameTime(old.ModTime(), a.Modified) {
		return false
	}
	return a.Original == nil || t.equals(name, old, *a.Original)
}

// equals reports whether the file name, which info describes, has the content of o.
func (t *Tree) equals(name string, info fs.FileInfo, o Original) bool {
	const part = 256 << 10
	for at := int64(0); at < info.Size(); at += part {
		size := int(min(part, info.Size()-at))
		is, err := t.ReadPart(name, sizeAndTime(info), at, size)
		if err != nil {
			return false
		}
		if want, err := o.Tree.ReadPart(o.Path, o.Revision, at, size); err != nil || !bytes.Equal(is, want) {
			return false
		}
	}
	return true
}

// former reports whether info is still what a copy of a file with this revision looks like.
func former(info fs.FileInfo, revision string) bool {
	size, when, ok := strings.Cut(revision, "-")
	nanos, err := strconv.ParseInt(when, 10, 64)
	return ok && err == nil && info.Mode().IsRegular() && size == strconv.FormatInt(info.Size(), 10) &&
		sameTime(info.ModTime(), time.Unix(0, nanos))
}

// sameTime allows for file systems that keep only every other second.
func sameTime(a, b time.Time) bool { return a.Sub(b).Abs() < 2*time.Second }
