package server

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/pty/holder"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// recoveredSpace is the name of the space for programs without a pane.
const recoveredSpace = "Recovered"

// held is the server's connection to the holder, the process that keeps the
// programs beyond the end of the server. A program has the ID of its pane as
// its key.
type held struct {
	mu      sync.Mutex // also held while the holder starts
	client  *holder.Client
	adopted bool
	over    bool // no more programs start

	replay sync.Mutex // see pane.resume
}

// holder returns the connection, and makes it if there is none any more. The
// caller holds no lock.
func (s *Server) holder() (*holder.Client, error) {
	h := &s.held
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.over {
		return nil, errStopping
	}
	if h.client != nil {
		select {
		case <-h.client.Done():
			h.client.Close()
			h.client = nil
		default:
			return h.client, nil
		}
	}
	c, err := s.opts.Holder()
	if err != nil {
		s.log.Warn("no connection to the holder", "err", err)
		return nil, err
	}
	h.client = c
	if !h.adopted {
		h.adopted = true // later a program without a pane is one that is ending
		s.adopt(c)
	}
	return c, nil
}

// adopt gives a pane to every running program that has none, because the
// server before crashed before it could save the pane. Nothing is lost and
// nothing runs unseen.
func (s *Server) adopt(c *holder.Client) {
	programs, err := c.List()
	if err != nil {
		s.log.Warn("listing the programs failed", "err", cause(err))
		return
	}
	if !slices.ContainsFunc(programs, func(p holder.Program) bool { return !p.Ended }) {
		s.dropPasted()
	}
	s.mu.Lock()
	programs = slices.DeleteFunc(programs, func(p holder.Program) bool { return s.panes[state.ID(p.Key)] != nil })
	s.mu.Unlock()
	for _, p := range programs {
		if p.Ended {
			s.drop(c, p.Key)
			continue
		}
		s.log.Info("program without a pane", "key", p.Key)
		err := s.update(launch{resume: true, was: earlier{lostEnv: true}}, func() error { return s.session.AdoptPane(state.ID(p.Key), recoveredSpace) })
		if err != nil {
			s.log.Warn("the program gets no pane", "key", p.Key, "err", err)
		}
	}
}

// drop ends a program that has no pane and removes it from the holder.
func (s *Server) drop(c *holder.Client, key string) {
	t, _, err := c.Attach(key)
	if err == nil {
		err = t.Kill()
	}
	if err != nil && !errors.Is(err, holder.ErrNoProgram) {
		s.log.Warn("ending a program failed", "key", key, "err", cause(err))
	}
}

// dropPane ends the program of a closed pane that had no connection to it.
func (s *Server) dropPane(id state.ID) {
	h := &s.held
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.client == nil {
		return
	}
	select {
	case <-h.client.Done(): // the holder is gone, and its programs with it
	default:
		s.drop(h.client, string(id))
	}
}

// endHolder ends the holder, or with leave only the connection to it. No
// program is left that the server has started and not left behind.
func (s *Server) endHolder(leave bool) {
	h := &s.held
	h.mu.Lock()
	defer h.mu.Unlock()
	h.over = true
	if h.client == nil {
		return
	}
	defer h.client.Close()
	if leave {
		return
	}
	limit := time.AfterFunc(stopTimeout, h.client.Close)
	defer limit.Stop()
	if err := h.client.Stop(); err != nil {
		s.log.Warn("ending the holder failed", "err", cause(err)) // a signal may have ended it
	}
}

// Leave is Stop, except that the programs go on for the next server. It needs
// Options.Holder.
func (s *Server) Leave() {
	s.stopOnce.Do(func() {
		s.leaving = true
		close(s.quit)
	})
}

func (c *client) serverHandover(none) (any, error) {
	if c.s.opts.Holder == nil {
		return nil, invalid("the programs end with this server")
	}
	c.s.log.Info("handover requested", "client", c.id)
	c.after = c.s.Leave
	return nil, nil
}

// adoptEarlier takes over what an earlier server has left.
func (s *Server) adoptEarlier() {
	if s.opts.Holder != nil {
		_, _ = s.holder() // panes show why it failed, and try again
	} else {
		s.dropPasted()
	}
}
