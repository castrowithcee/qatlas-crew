package server

import (
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	// gitPatience is how long a handover waits for git. It is short, as somebody
	// waits for the session to open.
	gitPatience = 10 * time.Second
	// partTime is how long clients may take to keep what is not saved.
	partTime = 2 * time.Second

	handoverPoll = 20 * time.Millisecond
)

var (
	errGitRuns     = errors.New("a git action is still running")
	errCommandRuns = errors.New("a command in a popup or in the background is still running")
)

// handover is what matters when another server is to take over. Server.mu guards it.
type handover struct {
	begun    bool // no more connections are taken
	commands int  // that run in the background
}

func (s *Server) commandOver() {
	s.mu.Lock()
	s.handover.commands--
	s.mu.Unlock()
	s.paneWork.Done()
}

func (c *client) serverHandover(p api.Handover) (any, error) {
	s := c.s
	switch {
	case s.opts.Holder == nil:
		return nil, invalid("the programs end with this server")
	case p.KeepAll && s.runsCommands():
		return nil, errCommandRuns
	case !s.finishGit(gitPatience):
		return nil, errGitRuns
	}
	s.log.Info("handover requested", "client", c.id)
	c.after = s.handOver
	return nil, nil
}

// runsCommands reports whether something runs that ends with this server.
func (s *Server) runsCommands() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		if c.popup != nil {
			return true
		}
	}
	return s.handover.commands > 0
}

// finishGit waits until no git action runs that changes a repository, and lets
// none start after that. It reports false if one takes longer than patience.
func (s *Server) finishGit(patience time.Duration) bool {
	g := &s.syncs
	for end := time.Now().Add(patience); ; {
		g.mu.Lock()
		g.closed = g.closed || g.running == 0
		done := g.closed
		g.mu.Unlock()
		if done || time.Now().After(end) {
			return done
		}
		select {
		case <-time.After(handoverPoll):
		case <-s.quit:
			return true
		}
	}
}

func (s *Server) gitOver() {
	s.syncs.mu.Lock()
	defer s.syncs.mu.Unlock()
	s.syncs.running--
}

// handOver tells the clients, gives them time to keep what is not saved, and
// leaves.
func (s *Server) handOver() {
	s.mu.Lock()
	s.handover.begun = true
	s.wakeClients()
	s.mu.Unlock()
	for end := time.Now().Add(partTime); s.hasWarned() && time.Now().Before(end); {
		time.Sleep(handoverPoll)
	}
	s.Leave()
}

// hasWarned reports whether a client is left that goes by itself.
func (s *Server) hasWarned() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		if c.wantsWarning() {
			return true
		}
	}
	return false
}

// wantsWarning is called with Server.mu held.
func (c *client) wantsWarning() bool {
	return c.attached && c.terminal == nil && c.conn.Agreed().Has(proto.CapHandover)
}

// farewell is the message about the handover, once. It is called with Server.mu
// held.
func (c *client) farewell() *proto.Message {
	if !c.s.handover.begun || c.warned || !c.wantsWarning() {
		return nil
	}
	c.warned = true
	return &proto.Message{Kind: proto.KindEvent, Seq: max(c.seq, 1), Method: api.EventHandover, Params: encode(api.Event{})}
}
