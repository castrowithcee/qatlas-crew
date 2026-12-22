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
	f, err := openLogFile(s.LogFile())
	if err != nil {
		return err
	}
	adoptStderr(f)
	log := slog.New(slog.NewTextHandler(&logWriter{f: f, path: s.LogFile(), max: maxLog}, nil)).With("pid", os.Getpid())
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

func (s *Session) host(log *slog.Logger, serve func(proto.Listener, *slog.Logger) error) (*os.File, error) {
	if _, err := s.exists(); err != nil {
		return nil, err
	}
	addr, err := s.address()
	if err != nil {
		return nil, err
	}
	// The lock can be held by a server that runs, by one that is stopping and
	// for a moment by someone who looks at it or deletes the session. Only a
	// server that answers makes this one superfluous.
	lock, err := takeLock(s.lockFile(), startTimeout, func() bool {
		conn, err := s.dial(time.Now().Add(startTimeout), nil)
		if err == nil {
			_ = conn.Close()
		}
		return err == nil || errors.Is(err, errOtherVersion)
	})
	if errors.Is(err, errLocked) {
		return nil, fmt.Errorf("session %q: %w", s.name, ErrRunning)
	}
	if err != nil {
		return nil, err
	}
	if err := writePID(lock); err != nil {
		return lock, err
	}
	if err := os.MkdirAll(s.dir(), 0o700); err != nil {
		return lock, err
	}
	l, err := proto.Listen(addr) // replaces a socket left by a crash
	if err != nil {
		return lock, err
	}
	return lock, serve(l, log)
}
