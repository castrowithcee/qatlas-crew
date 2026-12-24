// Connections to the terminal of one pane follow herdr
// (src/server/headless.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodTerminalObserve] = handle((*client).terminalObserve)
	methods[api.MethodTerminalAttach] = handle((*client).terminalTake)
	methods[api.MethodTerminalControl] = handle((*client).terminalTake)
}

// terminal is what a connection to one pane has. Server.mu guards it.
type terminal struct {
	pane   *pane
	writer bool   // it has the size and the input of the pane
	closed string // why it ended, "" while it lasts
	told   bool   // the client has been told why
}

func (c *client) terminalObserve(p api.Target) (any, error) {
	return nil, c.openTerminal(p.ID, false, func(*terminal) error { return nil })
}

func (c *client) terminalTake(p api.TerminalOpen) (any, error) {
	if err := checkRoom(p.Cols, p.Rows); err != nil {
		return nil, err
	}
	return nil, c.openTerminal(p.Pane, true, func(t *terminal) error {
		if owner := c.s.terminalOwner(t.pane); owner != nil {
			if !p.Takeover {
				return invalid("another client has the terminal of this pane, take it over to replace it")
			}
			owner.terminal.writer, owner.terminal.closed = false, "terminal attach taken over"
		}
		t.pane.setDirect(p.Cols, p.Rows, state.Cell{})
		return nil
	})
}

// openTerminal makes the connection one to the terminal of a pane, which gets
// screens but no view.
func (c *client) openTerminal(id state.ID, writer bool, take func(*terminal) error) error {
	return c.s.update(launch{}, func() error {
		if c.attached || c.subscribed || c.terminal != nil {
			return invalid("the connection is in use already")
		}
		p := c.s.panes[id]
		if p == nil {
			return fmt.Errorf("%w: pane %q", state.ErrNotFound, truncate(string(id), 64))
		}
		t := &terminal{pane: p, writer: writer}
		if err := take(t); err != nil {
			return err
		}
		c.terminal, c.sending = t, true
		c.s.sync(launch{}) // no event says that there is a new watcher
		// The answer must reach the client before the first screen.
		c.after = func() {
			c.s.clientWork.Add(1)
			go c.send()
		}
		return nil
	})
}

// terminalOwner returns who controls the terminal of p. The caller holds s.mu.
func (s *Server) terminalOwner(p *pane) *client {
	for c := range s.clients {
		if t := c.terminal; t != nil && t.writer && t.pane == p {
			return c
		}
	}
	return nil
}

// releaseTerminal gives the pane back its size. The caller holds s.mu.
func (c *client) releaseTerminal() {
	if t := c.terminal; t != nil && t.writer {
		t.writer = false
		t.pane.setDirect(0, 0, state.Cell{})
	}
}

// terminalNews is what a connection to one pane gets: its screen, or once why
// it ended. The caller holds s.mu.
func (s *Server) terminalNews(c *client, n news) news {
	t := c.terminal
	if t.closed == "" && s.panes[t.pane.id] != t.pane {
		t.closed, t.writer = "the pane has closed", false
	}
	switch {
	case t.closed == "":
		n.panes = []*pane{t.pane}
	case !t.told:
		t.told = true
		n.events = append(n.events, &proto.Message{
			Kind: proto.KindEvent, Seq: max(s.session.EventSeq, 1), Method: api.EventTerminalClosed,
			Params: encode(api.Event{Pane: t.pane.id, Text: t.closed}),
		})
	}
	return n
}
