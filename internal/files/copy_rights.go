package files

import (
	"io/fs"
	"runtime"
	"time"
)

// StampFolder sets the time of a folder and takes from its owner what a.Mode does not allow, once everything is in it.
func (t *Tree) StampFolder(a Arrival) error {
	name, err := checkArrival(a.Path)
	if err != nil {
		return err
	}
	old, err := t.there(name)
	if err != nil {
		return copyError(err)
	}
	if old == nil || !old.IsDir() {
		return ErrOtherKind
	}
	if err := t.root.Chtimes(name, time.Time{}, a.Modified); err != nil {
		return copyError(err)
	}
	mode := ownerLimited(old.Mode(), a.Mode)
	if mode == old.Mode() || runtime.GOOS == "windows" { // where the mark for it says nothing about a folder
		return nil
	}
	return copyError(t.root.Chmod(name, mode))
}

// protect takes from the owner of a new file what its original did not allow, such as to write. One that moves here gets
// its rights when it is handed over.
func (in *Incoming) protect() error {
	if in.a.Original != nil {
		return nil
	}
	info, err := in.f.Stat()
	if err != nil {
		return err
	}
	mode := ownerLimited(info.Mode(), in.a.Mode)
	if mode == info.Mode() {
		return nil
	}
	if runtime.GOOS == "windows" { // which knows only one mark for all
		mode &^= 0o222
	}
	return setMode(in.f, mode)
}

// ownerLimited is mode without the permissions of the owner that want lacks, unless want is not known.
func ownerLimited(mode, want fs.FileMode) fs.FileMode {
	if want.Perm() == 0 {
		return mode
	}
	return mode &^ (0o700 &^ want)
}
