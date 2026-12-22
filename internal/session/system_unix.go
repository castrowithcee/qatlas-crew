//go:build unix

package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// maxSocketPath is what fits into a socket address with its closing zero
// byte: 107 bytes on Linux, 103 on macOS.
const maxSocketPath = len(syscall.RawSockaddrUnix{}.Path) - 1

// socketFile is short, because the length of its path is limited. role is
// empty for the server.
func (s *Session) socketFile(role ...string) string {
	return filepath.Join(s.layout.Run(), shortHash(append([]string{s.name}, role...)...)+".sock")
}

// address is where the server of the session listens, or another process with
// the given role.
func (s *Session) address(role ...string) (string, error) {
	path := s.socketFile(role...)
	if len(path) > maxSocketPath {
		return "", fmt.Errorf("the data directory %s is too long: its path may have at most %d bytes on this system. "+
			"Set QCREW_HOME to a shorter one", s.layout.Root, maxSocketPath-(len(path)-len(s.layout.Root)))
	}
	return path, nil
}

// lockFile takes an exclusive or shared lock on f without waiting.
func lockFile(f *os.File, exclusive bool) error {
	how := unix.LOCK_SH
	if exclusive {
		how = unix.LOCK_EX
	}
	err := unix.Flock(int(f.Fd()), how|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return errLocked
	}
	return os.NewSyscallError("flock", err)
}

// launchDirect starts the server in a session of its own: it has no controlling
// terminal, so neither the end of the terminal nor its keys reach it.
func launchDirect(c launchCommand) (*process, error) {
	keepDescriptors()
	cmd := c.cmd()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return startProcess(cmd)
}

// launchHolder needs no more than a session of its own: the server has left
// the terminal app already, and launchd leaves a process group of its own
// alone.
func launchHolder(c launchCommand) (*process, error) { return launchDirect(c) }

// keepDescriptors keeps descriptors this process has inherited, such as a pipe
// of the shell, out of its children. The Go runtime already does so for those
// it opens itself.
func keepDescriptors() {
	entries, err := os.ReadDir("/dev/fd")
	if err != nil {
		return
	}
	for _, e := range entries {
		if fd, err := strconv.Atoi(e.Name()); err == nil && fd > 2 {
			unix.CloseOnExec(fd)
		}
	}
}

// adoptStderr has nothing to do: a server that was launched writes its errors
// to the log already, and one started by hand writes them to its terminal.
func adoptStderr(*os.File) {}
