package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"runtime"
	"slices"
)

var (
	// ErrStale keeps an original that is no longer what was copied.
	ErrStale = errors.New("it changed after it was copied")
	// ErrNoCopy keeps an original whose copy is not there as a whole.
	ErrNoCopy = errors.New("its copy is not complete")

	errUnwritten = fmt.Errorf("%w: it could not be written to the disk", ErrNoCopy)
)

// Handed is an entry of a tree that was copied to another file system, with what it was then.
type Handed struct {
	Path     string // of the original
	To       string // of the copy, below its folder
	Kind     Kind
	Revision string // of a file, as Walk has found it
	Target   string // of a link
	// Made says that the copy of a folder is new, so that it gets the rights of the original.
	Made bool
}

// HandOver ends the move of entries to another file system: it removes each original that is still what was copied, if
// the copy in the folder is whole. Before that the copy gets the owner, the rights and the attributes of the original as
// far as its file system has them, and is written to the disk with the folders above it. An original that is gone is no
// error. What a folder holds has to come before the folder. There is one error for each entry.
func (t *Tree) HandOver(folder *Tree, all []Handed) []error {
	out := make([]error, len(all))
	synced := map[string]error{}
	for i, h := range all {
		there, err := t.settle(folder, h)
		if there && err == nil {
			err = folder.keep(path.Dir(h.To), synced)
		}
		if out[i] = err; errors.Is(err, errUnwritten) {
			t.drop(folder, h)
		}
	}
	for i, h := range all {
		if out[i] == nil {
			out[i] = t.release(folder, h)
		}
	}
	return out
}

// keep writes the folder dir and those above it to the disk, each once.
func (t *Tree) keep(dir string, synced map[string]error) error {
	for ; ; dir = path.Dir(dir) {
		err, done := synced[dir]
		if !done {
			err = t.syncFolder(dir)
			synced[dir] = err
		}
		if err != nil || dir == "." {
			return err
		}
	}
}

func (t *Tree) syncFolder(dir string) error {
	if err := fault("hand over folder"); err != nil {
		return errUnwritten
	}
	f, err := t.root.Open(dir)
	if errors.Is(err, fs.ErrPermission) || runtime.GOOS == "windows" { // where a folder cannot be written this way
		if err == nil {
			_ = f.Close()
		}
		return nil
	}
	if err != nil {
		return copyError(err)
	}
	defer func() { _ = f.Close() }()
	if err := f.Sync(); err != nil && !slices.ContainsFunc(noSync, func(e error) bool { return errors.Is(err, e) }) {
		return errUnwritten
	}
	return nil
}

// drop removes the copy of h that did not reach the disk, unless somebody has changed it or it is the only one left. The
// system tells of such an error only once, so another try would take the copy for a good one.
func (t *Tree) drop(folder *Tree, h Handed) {
	writes.Lock()
	defer writes.Unlock()
	if info, err := t.original(h); err != nil || info == nil {
		return
	}
	if info, err := folder.there(h.To); err == nil && info != nil && (h.Kind == KindLink || looksLike(info, h.Revision)) {
		_ = folder.root.Remove(h.To)
	}
}

// settle checks the copy of h and makes it last. It reports false if there is no original any more.
func (t *Tree) settle(folder *Tree, h Handed) (bool, error) {
	to, err := checkArrival(h.To)
	if err != nil {
		return false, err
	}
	info, err := t.original(h)
	if err != nil || info == nil {
		return false, err
	}
	if err := folder.holds(to, info, h); err != nil {
		return true, err
	}
	if h.Kind != KindFile {
		return true, nil
	}
	return true, t.handRights(folder, h.Path, to, info)
}

// original describes the original of h, nil if it is gone.
func (t *Tree) original(h Handed) (fs.FileInfo, error) {
	if h.Path == "" {
		return nil, ErrRoot
	}
	name, err := Check(h.Path)
	if err != nil {
		return nil, err
	}
	info, err := t.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, copyError(err)
	}
	if !t.is(name, info, h) {
		return nil, ErrStale
	}
	return info, nil
}

// release removes the original of h, whose copy is settled.
func (t *Tree) release(folder *Tree, h Handed) error {
	if h.Kind == KindDir && h.Made { // now, as they may keep out what has to be done in it before
		if info, err := t.original(h); err == nil && info != nil {
			if err := t.handRights(folder, h.Path, h.To, info); err != nil {
				return err
			}
		}
	}
	if err := fault("hand over"); err != nil {
		return err
	}
	writes.Lock()
	defer writes.Unlock()
	info, err := t.original(h) // it may have changed while the copy was written to the disk
	if err != nil || info == nil {
		return err
	}
	if err := folder.holds(h.To, info, h); err != nil { // so may the copy
		return err
	}
	return t.remove(h.Path, info, false)
}

// holds checks that the entry to is a whole copy of h, whose original old describes.
func (t *Tree) holds(to string, old fs.FileInfo, h Handed) error {
	there, err := t.there(to)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return copyError(err)
	}
	if there == nil || os.SameFile(old, there) || h.Kind == KindFile && there.Size() != old.Size() {
		return ErrNoCopy
	}
	h.Revision = sizeAndTime(there) // its own
	if !t.is(to, there, h) {
		return ErrNoCopy
	}
	return nil
}

// is reports whether the entry name, which info describes, is the one of h.
func (t *Tree) is(name string, info fs.FileInfo, h Handed) bool {
	if kindOf(info.Mode()) != h.Kind {
		return false
	}
	switch h.Kind {
	case KindDir:
		return true
	case KindFile:
		return sizeAndTime(info) == h.Revision
	case KindLink:
		target, err := t.root.Readlink(name)
		return err == nil && slashed(target) == h.Target
	}
	return false
}

// handRights gives the copy to what the original name has besides its content, and writes a file to the disk.
func (t *Tree) handRights(folder *Tree, name, to string, info fs.FileInfo) error {
	read := os.O_RDONLY | openFlags
	var f *os.File
	err := fs.ErrPermission
	if !info.IsDir() {
		f, err = folder.root.OpenFile(to, os.O_WRONLY|openFlags, 0)
	}
	// An earlier try may have got as far as to make the copy read-only, which comes after all else.
	last := errors.Is(err, fs.ErrPermission)
	if last {
		f, err = folder.root.OpenFile(to, read, 0)
	}
	if err != nil {
		return copyError(err)
	}
	defer func() { _ = f.Close() }()
	from, err := t.root.OpenFile(name, read, 0)
	if err != nil {
		return copyError(err)
	}
	defer func() { _ = from.Close() }()
	// Not every file system has all of this, and that is no reason to refuse the move.
	mode := info.Mode()
	if keepOwner(f, info) != nil {
		mode = narrowed(mode)
	}
	if handAttributes(f, from) != nil {
		mode &= fs.ModeDir | 0o700 // nobody knows whom the access list has kept out
	}
	err = fault("hand over sync")
	if err == nil && !(last && runtime.GOOS == "windows") { // which does not write what is open to be read
		err = f.Sync()
	}
	if err != nil && !info.IsDir() {
		return errUnwritten
	}
	_ = setMode(f, mode)
	return nil
}

// narrowed is mode for a copy with another owner or group. Nobody knows who of the new group was in the old one, so the
// group and all others get only what both had.
func narrowed(mode fs.FileMode) fs.FileMode {
	both := mode >> 3 & mode & 0o007
	return mode&(fs.ModeDir|0o700) | both<<3 | both
}
