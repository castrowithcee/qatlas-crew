package files

import (
	"errors"
	"io/fs"
	"os"
)

var (
	// ErrStale keeps an original that is no longer what was copied.
	ErrStale = errors.New("it changed after it was copied")
	// ErrNoCopy keeps an original whose copy is not there as a whole.
	ErrNoCopy = errors.New("its copy is not complete")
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

// HandOver ends the move of an entry to another file system: it removes the original, if that is still what was
// copied and the copy in the folder is whole. Before that the copy gets the owner, the rights and the attributes of
// the original as far as its file system has them, and is written to the disk. An original that is gone is no error.
// What a folder holds has to be handed over before the folder.
func (t *Tree) HandOver(folder *Tree, h Handed) error {
	if h.Path == "" {
		return ErrRoot
	}
	name, err := Check(h.Path)
	if err != nil {
		return err
	}
	to, err := checkArrival(h.To)
	if err != nil {
		return err
	}
	writes.Lock()
	defer writes.Unlock()
	info, err := t.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return copyError(err)
	}
	if !t.is(name, info, h) {
		return ErrStale
	}
	if err := folder.holds(to, info, h); err != nil {
		return err
	}
	if h.Kind == KindFile || h.Kind == KindDir && h.Made {
		if err := t.handRights(folder, name, to, info); err != nil {
			return copyError(err)
		}
	}
	if err := fault("hand over"); err != nil {
		return err
	}
	// It may have changed while the copy was written to the disk.
	if info, err = t.root.Lstat(name); err != nil || !t.is(name, info, h) {
		return ErrStale
	}
	return t.remove(name, info, false)
}

// holds checks that the entry to is a whole copy of h, whose original old describes.
func (t *Tree) holds(to string, old fs.FileInfo, h Handed) error {
	there, err := t.there(to)
	if err != nil {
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
	if kindOf(info) != h.Kind {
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
	how := os.O_WRONLY | openFlags
	if info.IsDir() {
		how = os.O_RDONLY | openFlags
	}
	f, err := folder.root.OpenFile(to, how, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	from, err := t.root.OpenFile(name, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	// Not every file system has all of this, and that is no reason to refuse the move.
	mode := info.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
	if owner, list := keepOwner(f, info), handAttributes(f, from); owner != nil || list != nil {
		mode = narrowed(mode)
	}
	_ = setMode(f, mode)
	if info.IsDir() {
		return nil
	}
	if err := fault("hand over sync"); err != nil {
		return err
	}
	return f.Sync()
}

// narrowed is mode for a copy with another owner or group or without the access list, whose limits the rights of the
// group are where there is one: that group gets only what everybody has.
func narrowed(mode fs.FileMode) fs.FileMode {
	perm := mode.Perm()
	return perm&^0o070 | perm&(perm&0o007<<3)
}
