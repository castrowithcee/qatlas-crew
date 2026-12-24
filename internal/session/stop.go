package session

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// stopTimeout is longer than a server takes to end stubborn programs.
const stopTimeout = 30 * time.Second

// Stop ends the server of the session with all its programs, and returns when
// the processes of the session are gone. Programs that a crashed server has
// left are ended too.
func (s *Session) Stop() error {
	deadline := time.Now().Add(stopTimeout)
	conn, err := s.connect(nil)
	crashed := errors.Is(err, ErrNotRunning)
	switch {
	case errors.Is(err, ErrUnknown):
		return err
	case errors.Is(err, ErrOtherVersion):
		return s.explain(err)
	case crashed:
		if held, herr := isLocked(s.holderLock()); herr != nil || !held {
			return errors.Join(err, herr)
		}
	default:
		if err == nil {
			err = requestEnd(conn, api.MethodServerStop, deadline)
		}
		// A server that does not answer may be stopping already.
		if err := s.waitForEnd(deadline, err); err != nil {
			return err
		}
	}
	// No other server may take over the programs that are about to end.
	lock, err := takeLock(s.lockFile(), deleteTimeout, nil)
	if errors.Is(err, errLocked) {
		if crashed {
			return fmt.Errorf("session %q: %w again, stop it once more", s.name, ErrRunning)
		}
		return nil // it has stopped, and somebody has started it anew
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	return s.stopHolder(deadline)
}

// waitForEnd returns when no server runs. cause is why it may not end.
func (s *Session) waitForEnd(deadline time.Time, cause error) error {
	for {
		running, err := isLocked(s.lockFile())
		if err != nil || !running {
			return err
		}
		if time.Now().After(deadline) {
			if cause == nil {
				cause = errors.New("it did not stop in time")
			}
			return s.explain(cause)
		}
		time.Sleep(pollInterval)
	}
}

// requestEnd calls a method that ends the server and returns when the server
// has closed the connection. It closes conn.
func requestEnd(conn *proto.Conn, method string, deadline time.Time) error {
	defer conn.Close()
	limit := time.AfterFunc(time.Until(deadline), func() { _ = conn.Close() })
	defer limit.Stop()
	if err := conn.Send(&proto.Message{Kind: proto.KindRequest, ID: 1, Method: method}); err != nil {
		return err
	}
	for {
		in, err := conn.Recv()
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return err
		case in.Message != nil && in.Message.Error != nil:
			return in.Message.Error
		}
	}
}

// Restart replaces the server of the session by one of this program. The
// programs of the session go on. It also brings back a session whose server
// has crashed. If it fails before the old server has ended, that one stays.
func (s *Session) Restart() error {
	if err := s.mustExist(); err != nil {
		return err
	}
	held, err := isLocked(s.holderLock())
	if err != nil {
		return err
	}
	if err := s.checkHolder(); err != nil {
		return err
	}
	deadline := time.Now().Add(stopTimeout)
	conn, err := s.connect(nil)
	switch {
	case errors.Is(err, ErrNotRunning) && held:
	case errors.Is(err, ErrOtherVersion):
		if !held {
			return s.explainKeeps(err)
		}
		// It cannot be asked. The programs do not depend on it, and what it has
		// not saved are changes of the last seconds.
		if err := s.killServer(); err != nil {
			return err
		}
		if err := s.waitForEnd(deadline, nil); err != nil {
			return err
		}
	case errors.Is(err, ErrNotRunning):
		return err
	case err != nil:
		return s.explain(err)
	default:
		err := requestEnd(conn, api.MethodServerHandover, deadline)
		var refused *proto.Error
		if errors.As(err, &refused) {
			return s.explainKeeps(refused)
		}
		if err := s.waitForEnd(deadline, err); err != nil {
			return err
		}
	}
	conn, err = s.Start()
	if err != nil {
		return err
	}
	return conn.Close()
}

func (s *Session) explainKeeps(err error) error {
	return fmt.Errorf("session %q: its server cannot leave the programs to another one (%w). Stop the session with the qcrew that started it",
		s.name, err)
}

// killServer ends the process that holds the lock of the session.
func (s *Session) killServer() error {
	running, err := isLocked(s.lockFile())
	if err != nil || !running {
		return err
	}
	pid := readPID(s.lockFile())
	if pid <= 0 {
		return fmt.Errorf("session %q: its server is unknown", s.name)
	}
	p, err := os.FindProcess(pid)
	if err == nil {
		err = p.Kill()
	}
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}
