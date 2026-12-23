package session

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

var errLocked = errors.New("the lock is held")

const pollInterval = 50 * time.Millisecond

// tryLock takes the lock at path or returns errLocked. The operating system
// releases it when the file is closed, at the latest when the process ends.
// Child processes do not inherit it.
func tryLock(path string) (*os.File, error) {
	for {
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return nil, err
		}
		if err := lockFile(f, true); err != nil {
			_ = f.Close()
			return nil, err
		}
		// Someone may have deleted the file between the open and the lock. A
		// lock on a deleted file excludes nobody.
		mine, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		if now, err := os.Stat(path); err == nil && os.SameFile(mine, now) {
			return f, nil
		}
		_ = f.Close()
	}
}

// takeLock is tryLock with some patience. It gives up early when stop returns
// true.
func takeLock(path string, patience time.Duration, stop func() bool) (*os.File, error) {
	end := time.Now().Add(patience)
	for {
		f, err := tryLock(path)
		if !errors.Is(err, errLocked) || time.Now().After(end) || stop != nil && stop() {
			return f, err
		}
		time.Sleep(pollInterval)
	}
}

// isLocked reports whether a process holds the lock at path.
func isLocked(path string) (bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	err = lockFile(f, false)
	if errors.Is(err, errLocked) {
		return true, nil
	}
	return false, err
}

// writePID notes who holds the lock. The length is always the same, so that
// nothing of an earlier note remains.
func writePID(f *os.File) error {
	_, err := f.WriteAt(fmt.Appendf(nil, "%-15d\n", os.Getpid()), 0)
	return err
}

// readPID returns who holds the lock at path, 0 if that is unknown.
func readPID(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 32))
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid
}

// describeHolder names the process that holds the lock at path.
func describeHolder(path string) string {
	if pid := readPID(path); pid != 0 {
		return fmt.Sprintf("process %d", pid)
	}
	return "its process"
}

// TryLock takes the lock at path for this process, without waiting. ok is false while another process holds it.
func TryLock(path string) (release func(), ok bool, err error) {
	f, err := tryLock(path)
	if errors.Is(err, errLocked) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return func() { _ = f.Close() }, true, nil
}
