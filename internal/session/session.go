// Package session starts, finds and ends the background servers of named
// sessions. A client uses it to reach a server, which it starts when none
// runs, and the server process uses it to become the only one of its session.
//
// The programs of a session belong to one more process, the holder, which the
// server starts and which outlives it, see package holder.
//
// What decides whether a server runs is a lock that the operating system
// releases when the server process ends, however that happens. The process id
// next to it never decides that.
//
// The package depends on neither the client nor the server.
package session

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// Default is the name of the session used when none is given.
const Default = "default"

const (
	maxName = 64
	// deleteTimeout covers another process that only looks at the lock.
	deleteTimeout = time.Second
)

var (
	// ErrRunning means the session has a running server.
	ErrRunning = errors.New("it is running")
	// ErrNotRunning means the session has no running server.
	ErrNotRunning = errors.New("it is not running")
	// ErrUnknown means there is no such session.
	ErrUnknown = errors.New("no such session")
)

// Session is a named session below one data directory. It need not exist yet.
type Session struct {
	name   string
	layout store.Layout
}

// Info describes an existing session.
type Info struct {
	Name    string
	Running bool
	Notice  string // about trouble with the saved session, mostly empty
	// Orphaned means that no server runs but programs do: it has crashed.
	Orphaned bool
}

// Open returns the session called name. It touches no files.
func Open(l store.Layout, name string) (*Session, error) {
	if err := checkName(name, runtime.GOOS == "windows"); err != nil {
		return nil, err
	}
	root, err := filepath.Abs(l.Root) // the server has another working directory
	if err != nil {
		return nil, err
	}
	return &Session{name: name, layout: store.Layout{Root: root}}, nil
}

// checkName accepts what is safe as a file name on this system.
func checkName(name string, windows bool) error {
	bad := func(why string) error { return fmt.Errorf("invalid session name %q: %s", name, why) }
	switch {
	case name == "":
		return bad("it is empty")
	case len(name) > maxName:
		return bad(fmt.Sprintf("it is longer than %d bytes", maxName))
	case name == "." || name == "..":
		return bad("it means a directory")
	case strings.Trim(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-") != "":
		return bad("only the letters A to Z, digits, '.', '_' and '-' are allowed")
	}
	if !windows {
		return nil
	}
	if strings.HasSuffix(name, ".") {
		return bad("Windows does not allow a dot at the end")
	}
	// A device name is reserved with any extension too.
	device, _, _ := strings.Cut(strings.ToUpper(name), ".")
	numbered := len(device) == 4 && (strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT")) &&
		device[3] >= '0' && device[3] <= '9'
	if numbered || slices.Contains([]string{"CON", "PRN", "AUX", "NUL"}, device) {
		return bad("Windows reserves it for a device")
	}
	return nil
}

// Name returns the name of the session.
func (s *Session) Name() string { return s.name }

// LogFile is where the server of the session writes its log.
func (s *Session) LogFile() string { return filepath.Join(s.layout.Logs(), s.name+".log") }

func sessionsDir(l store.Layout) string { return filepath.Join(l.State(), "sessions") }

// dir holds what is saved of the session. The session exists while it does.
func (s *Session) dir() string { return filepath.Join(sessionsDir(s.layout), s.name) }

// TempDir holds the temporary folders of the terminals of all sessions.
func (s *Session) TempDir() string { return s.layout.Tmp() }

// ClientFile is where clients of the session on this machine remember how they
// show it.
func (s *Session) ClientFile() string { return filepath.Join(s.dir(), "client.json") }

// ConfigFile is the settings file on this machine.
func (s *Session) ConfigFile() string { return s.layout.ConfigFile() }

// StateDir is where the server saves the session.
func (s *Session) StateDir() string { return s.dir() }

// SessionsDir holds the StateDir of every session.
func (s *Session) SessionsDir() string { return sessionsDir(s.layout) }

func (s *Session) lockFile() string { return filepath.Join(s.layout.Run(), s.name+".lock") }

// AgentLink is the path under which programs of the session find the SSH
// agent of the client that connected last. Empty on Windows, where the agent is
// a fixed service.
func (s *Session) AgentLink() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	// No longer than the name of a socket, which address has checked.
	return filepath.Join(s.layout.Run(), shortHash(s.name)+".ssh")
}

// shortHash names something in less space than its parts need.
func shortHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// exists reports whether the session exists. A file system that ignores case
// also finds a session under another spelling, which is an error: one session
// must not be taken for another.
func (s *Session) exists() (bool, error) {
	entries, err := os.ReadDir(sessionsDir(s.layout))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if e.Name() == s.name {
			return true, nil
		}
	}
	if _, err := os.Lstat(s.dir()); err == nil {
		return false, fmt.Errorf("session %q exists with another spelling, see 'qcrew session list'", s.name)
	}
	return false, nil
}

// mustExist returns ErrUnknown unless the session exists.
func (s *Session) mustExist() error {
	ok, err := s.exists()
	if err == nil && !ok {
		err = fmt.Errorf("session %q: %w", s.name, ErrUnknown)
	}
	return err
}

// List returns all sessions below l, sorted by name.
func List(l store.Layout) ([]Info, error) {
	entries, err := os.ReadDir(sessionsDir(l))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Info
	for _, e := range entries {
		s, err := Open(l, e.Name())
		if err != nil || !e.IsDir() {
			continue // not made by qcrew
		}
		running, err := isLocked(s.lockFile())
		if err != nil {
			return nil, err
		}
		out = append(out, Info{
			Name: s.name, Running: running, Notice: store.ReadNotice(s.dir()),
			Orphaned: !running && s.HoldsPrograms(),
		})
	}
	return out, nil
}

// Delete removes the files of a session without a server. Programs that a
// crashed one has left are ended. A *KeptError means that the session is
// deleted, but not all of its temporary folders.
func (s *Session) Delete() error {
	if err := s.mustExist(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.layout.Run(), 0o700); err != nil {
		return err
	}
	lock, err := takeLock(s.lockFile(), deleteTimeout, nil)
	if errors.Is(err, errLocked) {
		return fmt.Errorf("session %q: %w, stop it first", s.name, ErrRunning)
	}
	if err != nil {
		return err
	}
	if err := s.stopHolder(time.Now().Add(stopTimeout)); err != nil {
		_ = lock.Close()
		return err
	}
	// The directory goes last, so that a failed deletion can be repeated.
	files := []string{s.LogFile(), s.LogFile() + oldLog, s.holderLock(), s.turnLock()}
	if path := s.socketFile(); path != "" {
		files = append(files, path, s.socketFile(HolderCommand), s.AgentLink())
	}
	for _, f := range files {
		if err = os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = lock.Close()
			return err
		}
	}
	kept := s.removeTemp()
	err = os.RemoveAll(s.dir())
	// Unix removes the file while the lock is held, so that nobody else can
	// have taken it. Windows removes no open file, but then also none that
	// another process has opened meanwhile.
	if os.Remove(s.lockFile()) != nil {
		_ = lock.Close()
		_ = os.Remove(s.lockFile())
	}
	_ = lock.Close()
	if err == nil && len(kept) > 0 {
		return &KeptError{Folders: kept}
	}
	return err
}
