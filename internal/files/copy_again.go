package files

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
)

// Original is a file that is copied within the machine, which can be compared with what has the name.
type Original struct {
	Tree           *Tree
	Path, Revision string
	// Former is the Name of the copy that an earlier try has made. It is replaced if nobody has changed it.
	Former string
}

// replaceBy refuses to put the file of a in the place of old, with ErrPresent if it is that already.
func (t *Tree) replaceBy(name string, old fs.FileInfo, a Arrival) error {
	switch {
	case a.Again && t.present(name, old, a):
		return ErrPresent
	case a.Original != nil && t.former(name, old, a.Original.Former):
		return nil
	}
	return t.replaceable(name, old, a.Replace)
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

// looksLike reports whether info has the size and the time of a revision from Walk.
func looksLike(info fs.FileInfo, revision string) bool {
	size, when, ok := strings.Cut(revision, "-")
	nanos, err := strconv.ParseInt(when, 10, 64)
	return ok && err == nil && info.Mode().IsRegular() && size == strconv.FormatInt(info.Size(), 10) &&
		sameTime(info.ModTime(), time.Unix(0, nanos))
}

// Name tells the file from all others once it is committed, for Original.Former. It is "" if the system cannot.
func (in *Incoming) Name() string { return in.id }

func (in *Incoming) identify() string { return identify(in.f, in.a) }

func identify(f *os.File, a Arrival) string {
	id := fileID(f)
	if id == "" || a.Modified.IsZero() {
		return ""
	}
	return fmt.Sprintf("%s@%d-%d", id, a.Size, a.Modified.UnixNano())
}

// NameOf is Incoming.Name for a file of which Begin has said that it is there already.
func (t *Tree) NameOf(a Arrival) string {
	f, err := t.root.Open(a.Path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	return identify(f, a)
}

// former reports whether the file name, which info describes, is still the one that Name has told of.
func (t *Tree) former(name string, info fs.FileInfo, id string) bool {
	id, revision, ok := strings.Cut(id, "@")
	if !ok || !looksLike(info, revision) {
		return false
	}
	f, err := t.root.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return fileID(f) == id
}

// sameTime allows for file systems that keep only every other second.
func sameTime(a, b time.Time) bool { return a.Sub(b).Abs() < 2*time.Second }
