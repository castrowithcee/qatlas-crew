package files

import (
	"cmp"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// maxEntries bounds how much of a folder is listed.
const maxEntries = 100_000

// Kind says what an entry is.
type Kind string

// The kinds of entries.
const (
	KindFile  Kind = "file"
	KindDir   Kind = "dir"
	KindLink  Kind = "link" // also a junction of Windows
	KindOther Kind = "other"
)

// Entry is one entry of a folder.
type Entry struct {
	// Name is as the system has it, except where Broken.
	Name     string
	Kind     Kind
	Size     int64 // of a regular file
	Modified time.Time
	Hidden   bool
	// Target is where a link points, and OpenDir says that it leads to a folder below the root.
	Target  string
	OpenDir bool
	// Broken marks a name that is not valid UTF-8: it cannot be named in a path again.
	Broken bool
	// Owner is as Content.Owner.
	Owner string
	// Archive marks a file, or a link to one, that can be listed to see what it holds, for reading only.
	Archive bool
}

// IsFolder reports whether the entry can be listed.
func (e Entry) IsFolder() bool { return e.Kind == KindDir || e.OpenDir }

// List returns the entries of the folder rel, folders first, then by name. more says that some are left out. rel may
// also be an archive, or a folder in one.
func (t *Tree) List(rel string) (entries []Entry, more bool, err error) {
	if archive, inner, ok := t.split(rel, true); ok {
		return t.listArchive(archive, inner)
	}
	f, _, err := t.open(rel, true)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	found, err := f.ReadDir(maxEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	if len(found) > maxEntries {
		found, more = found[:maxEntries], true
	}
	entries = make([]Entry, 0, len(found))
	for _, d := range found {
		entries = append(entries, t.entry(rel, d))
	}
	sortEntries(entries)
	return entries, more, nil
}

func sortEntries(entries []Entry) {
	slices.SortFunc(entries, func(a, b Entry) int {
		if a.IsFolder() != b.IsFolder() {
			if a.IsFolder() {
				return -1
			}
			return 1
		}
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
	})
}

func (t *Tree) entry(dir string, d fs.DirEntry) Entry {
	name := d.Name()
	e := Entry{Name: name, Kind: KindOther, Hidden: strings.HasPrefix(name, ".")}
	// Info costs nothing on Windows and one lstat elsewhere. An entry that just vanished keeps its kind.
	if info, err := d.Info(); err == nil {
		e.Modified, e.Hidden = info.ModTime(), e.Hidden || hiddenAttr(info)
		e.Owner = foreignOwner(info)
		if info.Mode().IsRegular() {
			e.Size = info.Size()
		}
	}
	switch mode := d.Type(); {
	case mode.IsDir():
		e.Kind = KindDir
	case mode.IsRegular():
		e.Kind = KindFile
	case mode&(fs.ModeSymlink|fs.ModeIrregular) != 0:
		t.link(&e, join(dir, name), mode)
	}
	e.Archive = IsArchiveName(name) && (e.Kind == KindFile || e.Kind == KindLink && t.leadsToFile(join(dir, name)))
	if !utf8.ValidString(name) {
		e.Name, e.Broken, e.OpenDir, e.Archive = strings.ToValidUTF8(name, "\uFFFD"), true, false, false
	}
	return e
}

func (t *Tree) leadsToFile(link string) bool {
	info, err := t.root.Stat(link)
	return err == nil && info.Mode().IsRegular()
}

// link fills in a symbolic link or a junction, which Go reports as irregular.
func (t *Tree) link(e *Entry, path string, mode fs.FileMode) {
	target, err := t.root.Readlink(path)
	if err != nil && mode&fs.ModeSymlink == 0 {
		return
	}
	e.Kind, e.Target = KindLink, strings.ToValidUTF8(target, "\uFFFD")
	// Stat follows a link only as long as it stays below the root.
	info, err := t.root.Stat(path)
	e.OpenDir = err == nil && info.IsDir()
}
