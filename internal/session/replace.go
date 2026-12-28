package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// replaceTimeout is longer than a server takes to wait for git and for its
// clients, and to stop.
const replaceTimeout = 45 * time.Second

// turnLock is held by whoever replaces the server of the session.
func (s *Session) turnLock() string {
	return filepath.Join(s.layout.Run(), shortHash(s.name)+".turn")
}

// takeTurn waits until nobody else replaces the server of the session.
func (s *Session) takeTurn(patience time.Duration) (*os.File, error) {
	if err := s.layout.Ensure(); err != nil {
		return nil, err
	}
	turn, err := takeLock(s.turnLock(), patience, nil)
	if errors.Is(err, errLocked) {
		return nil, fmt.Errorf("session %q: another qcrew is replacing its server", s.name)
	}
	return turn, err
}

// Restart replaces the server of the session by one of this program. The
// programs of the session go on. It also brings back a session whose server
// has crashed. If it fails before the old server has ended, that one stays.
func (s *Session) Restart() error {
	if err := s.mustExist(); err != nil {
		return err
	}
	turn, err := s.takeTurn(replaceTimeout + startTimeout)
	if err != nil {
		return err
	}
	defer turn.Close()
	_, err = s.replace(false, time.Now().Add(replaceTimeout))
	return err
}

// Renew is Restart for a server that is older than this program, any other one
// stays. It also stays if something would end with it. Of several callers one
// replaces it. ended reports whether the older server has ended, which can be so
// with an error.
func (s *Session) Renew() (ended bool, err error) {
	return s.renew(replaceTimeout+startTimeout, replaceTimeout)
}

// renew waits that long for its turn and then for the end of the older server, which may still come later.
func (s *Session) renew(forTurn, forEnd time.Duration) (ended bool, err error) {
	turn, err := s.takeTurn(forTurn)
	if err != nil {
		return false, err
	}
	defer turn.Close()
	conn, err := s.connect(nil)
	if errors.Is(err, ErrNotRunning) {
		return true, nil
	}
	if err != nil {
		return false, s.explain(err)
	}
	peer := conn.Agreed().Peer
	_ = conn.Close()
	if !Older(peer, buildinfo.Version) {
		return true, nil
	}
	return s.replace(true, time.Now().Add(forEnd))
}

// replace is called with the turn taken. ended is that of Renew. With keepAll
// the server stays if anything ends with it.
func (s *Session) replace(keepAll bool, deadline time.Time) (ended bool, err error) {
	held, err := isLocked(s.holderLock())
	if err != nil {
		return false, err
	}
	if err := s.checkHolder(); err != nil {
		return false, err
	}
	conn, err := s.connect(nil)
	server := readPID(s.lockFile())
	switch {
	case errors.Is(err, ErrNotRunning) && held:
	case errors.Is(err, ErrOtherVersion) && keepAll:
		return false, s.explain(err) // it may be newer
	case errors.Is(err, ErrOtherVersion):
		if !held {
			return false, s.explainKeeps(err)
		}
		// It cannot be asked. The programs do not depend on it, and what it has
		// not saved are changes of the last seconds.
		if err := s.killServer(); err != nil {
			return false, err
		}
		if err := s.waitForEnd(server, deadline, nil); err != nil {
			return false, err
		}
	case errors.Is(err, ErrNotRunning):
		return false, err
	case err != nil:
		return false, s.explain(err)
	default:
		if err := s.requestHandover(conn, server, keepAll, deadline); err != nil {
			return false, err
		}
	}
	conn, err = s.Start()
	if err != nil {
		return true, err
	}
	return true, conn.Close()
}

// requestHandover asks the server for its end and waits for it.
func (s *Session) requestHandover(conn *proto.Conn, server int, keepAll bool, deadline time.Time) error {
	params, err := json.Marshal(api.Handover{KeepAll: keepAll})
	if err != nil {
		return err
	}
	err = requestEnd(conn, api.MethodServerHandover, params, deadline)
	var refused *proto.Error
	switch {
	case !errors.As(err, &refused):
		return s.waitForEnd(server, deadline, err)
	case refused.Code == api.CodeBusy:
		return fmt.Errorf("%s, so the server of session %q stays", refused.Message, s.name)
	}
	return s.explainKeeps(refused)
}

// Await waits until the session has a server again after the one before has
// left for it. It reports false if none comes.
func (s *Session) Await() bool {
	var without time.Time
	for end := time.Now().Add(replaceTimeout + startTimeout); time.Now().Before(end); time.Sleep(pollInterval) {
		conn, err := s.connect(nil)
		switch {
		case err == nil:
			_ = conn.Close()
			return true
		case errors.Is(err, ErrOtherVersion):
			return true // whoever opens the session hears why it cannot be
		case errors.Is(err, ErrUnknown):
			return false
		case !errors.Is(err, ErrNotRunning):
			without = time.Time{}
		case without.IsZero():
			without = time.Now()
		case time.Since(without) > startTimeout:
			return false
		}
	}
	return false
}
