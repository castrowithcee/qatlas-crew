//go:build !windows

package files

import (
	"io/fs"
	"strings"

	"golang.org/x/sys/unix"
)

// inFolder runs do with the open folder of the entry rel. Each folder on the way is opened by itself, so that no link
// is followed, also not one that leads to a place below the root.
func (t *Tree) inFolder(rel string, do func(dir int, name string) error) error {
	root, err := t.root.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	dir, parts := int(root.Fd()), strings.Split(rel, "/")
	for _, part := range parts[:len(parts)-1] {
		var next int
		err := uninterrupted(func() (err error) {
			next, err = unix.Openat(dir, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			return err
		})
		if err == unix.ELOOP || err == unix.ENOTDIR {
			return ErrLink
		}
		if err != nil {
			return err
		}
		defer func() { _ = unix.Close(next) }()
		dir = next
	}
	return uninterrupted(func() error { return do(dir, parts[len(parts)-1]) })
}

func uninterrupted(call func() error) error {
	for {
		if err := call(); err != unix.EINTR {
			return err
		}
	}
}

func (t *Tree) chmod(rel string, mode fs.FileMode) error {
	bits := uint32(mode.Perm())
	for bit, is := range map[fs.FileMode]uint32{
		fs.ModeSetuid: unix.S_ISUID, fs.ModeSetgid: unix.S_ISGID, fs.ModeSticky: unix.S_ISVTX,
	} {
		if mode&bit != 0 {
			bits |= is
		}
	}
	return t.inFolder(rel, func(dir int, name string) error { return chmodAt(dir, name, bits) })
}

func (t *Tree) chown(rel string, uid, gid int) error {
	return t.inFolder(rel, func(dir int, name string) error {
		return unix.Fchownat(dir, name, uid, gid, unix.AT_SYMLINK_NOFOLLOW)
	})
}
