//go:build !windows

package files

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"
)

// openFlags keeps the opening of a pipe that just replaced a file from waiting for a writer.
const openFlags = syscall.O_NONBLOCK

// hiddenAttr reports the hidden mark of the system, which only Windows has.
func hiddenAttr(fs.FileInfo) bool { return false }

// ownerID is the user a file belongs to.
func ownerID(info fs.FileInfo) (uint32, bool) {
	switch st := info.Sys().(type) {
	case *syscall.Stat_t:
		return st.Uid, true
	case *sftp.FileStat:
		return st.UID, true
	}
	return 0, false
}

// replaceable refuses a file that another one of the same owner, group and permissions would not equal. The
// service for more rights knows nothing about the rest, so this process looks itself.
func replaceable(path string) error {
	var st unix.Stat_t
	if unix.Lstat(path, &st) != nil {
		return ErrRights
	}
	if st.Nlink > 1 {
		return ErrHardLinked
	}
	return plainRights(path)
}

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

// keepAttributes gives f the extended attributes and the access list of from. Attributes the system guards are
// left to it, but the access list has to be the same.
func keepAttributes(f, from *os.File) error {
	names, err := attributes(from)
	if err != nil {
		return keepAccessList(f, from) // the file system has no attributes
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
	return keepAccessList(f, from) // last: it may forbid to change attributes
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

// setMode gives f permissions.
func setMode(f *os.File, mode fs.FileMode) error {
	return f.Chmod(mode & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky))
}

// newEntries is the attribute of a folder that holds the access list for what is made in it on Linux.
const newEntries = "system.posix_acl_default"

// handAttributes is keepAttributes for an entry that goes to another file system.
func handAttributes(f, from *os.File) error {
	if err := keepAttributes(f, from); err != nil {
		return err
	}
	list, err := attribute(from, newEntries)
	if err != nil || len(list) == 0 {
		_ = unix.Fremovexattr(int(f.Fd()), newEntries) // the folder above may have given it one
		return nil
	}
	if is, err := attribute(f, newEntries); err != nil || !bytes.Equal(is, list) {
		return ErrRights
	}
	return nil
}

// mayChange reports whether this process may add and remove entries of the folder at.
func mayChange(at string) bool { return unix.Access(at, unix.W_OK|unix.X_OK) == nil }

// apart reports that two folders are known to lie on different file systems. A move can find out that they do even if
// this does not.
func apart(a, b fs.FileInfo) bool {
	x, ok := a.Sys().(*syscall.Stat_t)
	y, also := b.Sys().(*syscall.Stat_t)
	return ok && also && x.Dev != y.Dev
}

// fileID tells the file of f from all others of its file system.
func fileID(f *os.File) string {
	if info, err := f.Stat(); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			return strconv.FormatUint(st.Ino, 10)
		}
	}
	return ""
}

// noSync is what file systems say that cannot write a folder to the disk by itself.
var noSync = []error{syscall.EINVAL, syscall.ENOTSUP, syscall.ENOSYS}

// otherDevice is what the system says about a rename to another file system.
const otherDevice = syscall.EXDEV

func isAbs(target string) bool { return path.IsAbs(target) }

// slashed is a link target with "/" between the names.
func slashed(target string) string { return target }

// What the system says of a new entry, see copyError. EINVAL comes from file systems with the names of Windows.
var (
	noRoom   = []error{syscall.ENOSPC, syscall.EDQUOT}
	tooLarge = []error{syscall.EFBIG}
	badName  = []error{syscall.ENAMETOOLONG, syscall.EILSEQ, syscall.EINVAL}
	notEmpty = []error{syscall.ENOTEMPTY}
	inUse    []error
)

// describe adds to info what this system knows besides.
func describe(info *fsys.Info, st fs.FileInfo) {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		info.UID, info.GID = int(sys.Uid), int(sys.Gid)
		const block = 512 // whatever the file system has
		info.Disk = fsys.Disk{Known: true, Used: int64(sys.Blocks) * block, Device: uint64(sys.Dev), Inode: uint64(sys.Ino),
			Links: uint64(sys.Nlink)}
	}
}
