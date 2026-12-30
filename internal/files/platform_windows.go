package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"golang.org/x/sys/windows"
)

const openFlags = 0

// hiddenAttr reports the hidden mark of the system.
func hiddenAttr(info fs.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}

func ownerID(fs.FileInfo) (uint32, bool) { return 0, false }

// replaceable refuses every file: there are no more rights to get here. So does plainRights.
func replaceable(string) error { return ErrRights }

func plainRights(string) error { return ErrRights }

// linkCount is how many names the file of f has.
func linkCount(f *os.File) (uint64, error) {
	var data syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &data); err != nil {
		return 0, err
	}
	return uint64(data.NumberOfLinks), nil
}

// keepAttributes gives f the access list and the marks of from, such as hidden.
func keepAttributes(f, from *os.File) error {
	info, err := from.Stat()
	if err != nil {
		return err
	}
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		name, err := windows.UTF16PtrFromString(f.Name())
		if err != nil {
			return err
		}
		const kept = windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM | windows.FILE_ATTRIBUTE_ARCHIVE |
			windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED
		if marks := data.FileAttributes & kept; marks != 0 && windows.SetFileAttributes(name, marks) != nil {
			return ErrRights
		}
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(from.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return ErrRights
	}
	list, _, err := sd.DACL()
	if err != nil {
		return nil // the file system has none
	}
	control, _, err := sd.Control()
	if err != nil {
		return ErrRights
	}
	what := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if control&windows.SE_DACL_PROTECTED != 0 {
		what = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	if windows.SetNamedSecurityInfo(f.Name(), windows.SE_FILE_OBJECT, what, nil, nil, list, nil) != nil {
		return ErrRights
	}
	return nil
}

// keepOwner and keepMode do nothing: whoever saves owns the new file, its rights are in the access list, and a
// read-only one is never replaced.
func keepOwner(*os.File, fs.FileInfo) error { return nil }

func keepMode(*os.File, fs.FileInfo) error { return nil }

// setMode marks f as read-only if nobody may write to it. The mark says nothing about a folder.
func setMode(f *os.File, mode fs.FileMode) error {
	if mode.IsDir() || mode.Perm()&0o222 != 0 {
		return nil
	}
	return os.Chmod(f.Name(), 0o444) // f may be open only to be read
}

// handAttributes is keepAttributes for an entry that goes to another drive. Rules that it had from its folder make way
// for those of the new one, as always here.
func handAttributes(f, from *os.File) error { return keepAttributes(f, from) }

// mayChange knows nothing here, where no more rights are to get.
func mayChange(string) bool { return true }

// apart knows nothing here: a move finds out by itself.
func apart(fs.FileInfo, fs.FileInfo) bool { return false }

// fileID tells the file of f from all others of its drive.
func fileID(f *os.File) string {
	var data syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &data) != nil {
		return ""
	}
	return strconv.FormatUint(uint64(data.FileIndexHigh)<<32|uint64(data.FileIndexLow), 10)
}

var noSync []error

// otherDevice is what the system says about a rename to another drive.
const otherDevice = windows.ERROR_NOT_SAME_DEVICE

func isAbs(target string) bool {
	return filepath.VolumeName(target) != "" || strings.HasPrefix(slashed(target), "/")
}

// slashed is a link target with "/" between the names.
func slashed(target string) string { return filepath.ToSlash(target) }

// What the system says of a new entry, see copyError.
var (
	noRoom   = []error{windows.ERROR_DISK_FULL, windows.ERROR_HANDLE_DISK_FULL, windows.ERROR_DISK_QUOTA_EXCEEDED}
	tooLarge = []error{windows.ERROR_FILE_TOO_LARGE}
	badName  = []error{windows.ERROR_INVALID_NAME, windows.ERROR_FILENAME_EXCED_RANGE}
	notEmpty = []error{windows.ERROR_DIR_NOT_EMPTY, syscall.ENOTEMPTY}
	inUse    = []error{windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION, windows.ERROR_USER_MAPPED_FILE}
)

// describe gives info the form it has for the kit on Windows: the permissions say only whether a file may be changed.
func describe(info *fsys.Info, st fs.FileInfo) {
	attributes := uint32(0)
	if sys, ok := st.Sys().(*syscall.Win32FileAttributeData); ok {
		attributes = sys.FileAttributes
	}
	mode := info.Mode.Type() &^ fs.ModeIrregular
	if mode == 0 && attributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		mode = fs.ModeDir
	}
	switch {
	case mode.IsDir():
		mode |= 0o755
	case attributes&windows.FILE_ATTRIBUTE_READONLY != 0:
		mode |= 0o444
	default:
		mode |= 0o644
	}
	info.Mode, info.Hidden, info.Attributes = mode, hiddenAttr(st), attributesFrom(attributes)
}

// chmod and chown are never called, see Access.rights.
func (t *Tree) chmod(string, fs.FileMode) error { return errors.ErrUnsupported }
func (t *Tree) chown(string, int, int) error    { return errors.ErrUnsupported }
