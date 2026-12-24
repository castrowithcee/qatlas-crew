package server

import (
	"errors"
	"fmt"
	"os"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() { methods[api.MethodPaneRetry] = handle((*client).retry) }

// folderError says that a restored pane has no program because its folder is
// not there. As in herdr, the pane then keeps its folder and command instead of
// a shell elsewhere.
type folderError struct {
	dir string
	err error
}

func (e folderError) Error() string {
	return fmt.Sprintf("the saved folder %s is not available", e.dir)
}

func (e folderError) Unwrap() error { return e.err }

// missing returns why a restored pane cannot start its program again: something
// is wrong with its folder, or it was the editor of editScrollback.
func (l launch) missing() error {
	if l.restored && l.scratch != "" {
		return errScratchOver
	}
	if !l.restored || l.Dir == "" {
		return nil
	}
	st, err := os.Stat(l.Dir)
	if err == nil && !st.IsDir() {
		err = errors.New("not a folder")
	}
	if err != nil {
		return folderError{l.Dir, err}
	}
	return nil
}

// retry starts the program of a pane whose start failed once more.
func (c *client) retry(at api.Target) (any, error) {
	return nil, c.s.update(launch{}, func() error {
		old := c.s.panes[at.ID]
		if old == nil {
			return fmt.Errorf("%w: pane %q", state.ErrNotFound, at.ID)
		}
		closed := false
		select {
		case <-old.quit: // its worktree is being removed
			closed = true
		default:
		}
		if closed || !old.information().Retry {
			return fmt.Errorf("%w that could be started again", errNotRunning)
		}
		old.leave() // the program of the pane is that of the new one from here on
		c.s.replace(old, old.launch, old.session())
		c.s.sync(launch{})
		return nil
	})
}

// replace puts a pane that starts l in the place of old, whose work is over. The
// caller holds s.mu and calls sync.
func (s *Server) replace(old *pane, l launch, session *state.AgentSession) {
	p := newPane(s, old.id, l)
	p.env = old.env
	p.tracker.RestoreSession(session)
	s.panes[old.id] = p
	s.paneWork.Add(1)
	go p.run()
	for c := range s.clients {
		c.resync[old.id] = true
	}
}
