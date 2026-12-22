package session

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// Host makes this process the server of the session and calls serve with its
// listener and log. It returns ErrRunning if the session has a server already.
// The session stays taken until this process ends, so call Host last.
func (s *Session) Host(serve func(proto.Listener, *slog.Logger) error) error {
	if err := s.layout.Ensure(); err != nil {
		return err
	}
	log, err := s.openLog()
	if err != nil {
		return err
	}
	lock, err := s.host(log, serve)
	switch {
	case errors.Is(err, ErrRunning):
		log.Info("another server runs already")
	case err != nil:
		log.Error("server failed", "err", err)
	}
	runtime.KeepAlive(lock)
	return err
}

// openLog opens the log of the session, which also gets a crash of this
// process.
func (s *Session) openLog() (*slog.Logger, error) {
	f, err := openLogFile(s.LogFile())
	if err != nil {
		return nil, err
	}
	adoptStderr(f)
	w := &logWriter{f: f, path: s.LogFile(), max: maxLog}
	return slog.New(slog.NewTextHandler(w, nil)).With("pid", os.Getpid()), nil
}

func (s *Session) host(log *slog.Logger, serve func(proto.Listener, *slog.Logger) error) (*os.File, error) {
	if _, err := s.exists(); err != nil {
		return nil, err
	}
	addr, err := s.address()
	if err != nil {
		return nil, err
	}
	lock, l, err := s.claim(s.lockFile(), addr, func() bool {
		conn, err := s.dial(time.Now().Add(startTimeout), nil)
		if err == nil {
			_ = conn.Close()
		}
		return err == nil || errors.Is(err, errOtherVersion)
	})
	if err != nil {
		return lock, err
	}
	if err := os.MkdirAll(s.dir(), 0o700); err != nil {
		return lock, errors.Join(err, l.Close())
	}
	return lock, serve(l, log)
}

// claim makes this process the only one with the lock at path and listens at
// addr. The lock can be held by a process that runs, by one that is stopping
// and for a moment by someone who looks at it or deletes the session. Only one
// that answers makes this one superfluous, then the error is ErrRunning.
func (s *Session) claim(path, addr string, answers func() bool) (*os.File, proto.Listener, error) {
	lock, err := takeLock(path, startTimeout, answers)
	if errors.Is(err, errLocked) {
		return nil, nil, fmt.Errorf("session %q: %w", s.name, ErrRunning)
	}
	if err != nil {
		return nil, nil, err
	}
	if err := writePID(lock); err != nil {
		return lock, nil, err
	}
	l, err := proto.Listen(addr) // replaces a socket left by a crash
	return lock, l, err
}
