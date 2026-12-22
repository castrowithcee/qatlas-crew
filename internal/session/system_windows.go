//go:build windows

package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// socketFile is empty: a named pipe is not a file.
func (s *Session) socketFile(...string) string { return "" }

// address is the name of the pipe of the session, or of another process with
// the given role. All pipes of the machine share one name space, which ignores
// case, so it depends on the data directory.
func (s *Session) address(role ...string) (string, error) {
	root := s.layout.Root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real // also turns a short 8.3 name into the long one
	}
	return "qcrew-" + shortHash(append([]string{strings.ToLower(root), strings.ToLower(s.name)}, role...)...), nil
}

// lockFile takes an exclusive or shared lock on f without waiting. It covers a
// byte far behind the content, because nobody else can read a locked range.
func lockFile(f *os.File, exclusive bool) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{OffsetHigh: 1})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
		return errLocked
	}
	return os.NewSyscallError("LockFileEx", err)
}

// adoptStderr sends the standard error stream, and with it the report of a
// crash, to f if this process has none.
func adoptStderr(f *os.File) {
	if h, err := windows.GetStdHandle(windows.STD_ERROR_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		return
	}
	if windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd())) == nil {
		os.Stderr = f
	}
}
