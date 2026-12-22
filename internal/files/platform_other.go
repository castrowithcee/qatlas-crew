//go:build !windows

package files

import (
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// openFlags keeps the opening of a pipe that just replaced a file from waiting for a writer.
const openFlags = syscall.O_NONBLOCK

// hiddenAttr reports the hidden mark of the system, which only Windows has.
func hiddenAttr(fs.FileInfo) bool { return false }

// linkCount is how many names the file of f has.
func linkCount(f *os.File) (uint64, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 1, nil
	}
	return uint64(st.Nlink), nil
}

// keepOwner gives f the owner and group of old.
func keepOwner(f *os.File, old fs.FileInfo) error {
	want, ok := old.Sys().(*syscall.Stat_t)
	info, err := f.Stat()
	if err != nil || !ok {
		return err
	}
	if has, ok := info.Sys().(*syscall.Stat_t); ok && has.Uid == want.Uid && has.Gid == want.Gid {
		return nil
	}
	if f.Chown(int(want.Uid), int(want.Gid)) != nil {
		return ErrRights
	}
	return nil
}

// accessList is the attribute that holds the access list of a file on Linux.
const accessList = "system.posix_acl_access"

// keepAttributes gives f the extended attributes of from, on Linux with its access list. Those the system
// guards are left to it, but the access list has to be the same.
// shortcut: the access lists of macOS are no attribute and are lost, only the C library reads them.
func keepAttributes(f, from *os.File) error {
	names, err := attributes(from)
	if err != nil {
		return nil // the file system has none
	}
	listed := false
	for _, name := range names {
		value, err := attribute(from, name)
		if err == nil {
			err = unix.Fsetxattr(int(f.Fd()), name, value, 0)
		}
		if name == accessList {
			listed = true
			if err != nil {
				return ErrRights
			}
		}
	}
	if !listed { // the folder may have given the new file one
		_ = unix.Fremovexattr(int(f.Fd()), accessList)
	}
	return nil
}

func attributes(f *os.File) ([]string, error) {
	size, err := unix.Flistxattr(int(f.Fd()), nil)
	if err != nil || size == 0 {
		return nil, err
	}
	buf := make([]byte, size)
	if size, err = unix.Flistxattr(int(f.Fd()), buf); err != nil {
		return nil, err
	}
	return strings.FieldsFunc(string(buf[:size]), func(r rune) bool { return r == 0 }), nil
}

func attribute(f *os.File, name string) ([]byte, error) {
	size, err := unix.Fgetxattr(int(f.Fd()), name, nil)
	if err != nil || size == 0 {
		return nil, err
	}
	buf := make([]byte, size)
	size, err = unix.Fgetxattr(int(f.Fd()), name, buf)
	return buf[:max(size, 0)], err
}

// keepMode gives f the permissions of old.
func keepMode(f *os.File, old fs.FileInfo) error {
	return f.Chmod(old.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky))
}

func isAbs(target string) bool { return path.IsAbs(target) }

// slashed is a link target with "/" between the names.
func slashed(target string) string { return target }
