package server

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodLeftoverList] = handle((*client).leftoverList)
}

// leftoverList answers later: the search can take a while.
func (c *client) leftoverList(none) (any, error) {
	return deferred(func() (any, error) {
		found, err := c.s.leftovers(c.s.terminals())
		if err != nil {
			return nil, err
		}
		return api.Leftovers{Processes: found}, nil
	}), nil
}

// terminals are all terminal panes of the session. One that is saved but has no
// program right now is nil, and still open.
func (s *Server) terminals() map[state.ID]*pane {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[state.ID]*pane{}
	for _, sp := range s.session.Spaces {
		for _, t := range sp.Tabs {
			if t.Kind == state.KindTerminal {
				out[t.Pane.ID] = s.panes[t.Pane.ID]
			}
		}
	}
	return out
}

// leftovers searches the system, so no lock may be held. open are the panes that
// count as open.
func (s *Server) leftovers(open map[state.ID]*pane) ([]api.Leftover, error) {
	out := []api.Leftover{}
	if s.opts.Session == "" { // nothing could be told apart from other sessions
		return out, nil
	}
	others := make(map[string][]pty.ProcessID, len(open))
	for id, p := range open {
		others[string(id)] = otherIDs(p)
	}
	found, err := pty.Leftovers(s.opts.Session, others)
	for _, one := range found {
		out = append(out, wireLeftover(one))
	}
	return out, err
}

func otherIDs(p *pane) []pty.ProcessID {
	if p == nil {
		return nil
	}
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	if term == nil {
		return nil
	}
	found, _ := term.Others() // not every system tells
	var ids []pty.ProcessID
	for _, one := range found {
		ids = append(ids, one.ID)
	}
	return ids
}

func wireLeftover(p pty.Leftover) api.Leftover {
	out := api.Leftover{
		Pane: state.ID(cleanText(p.Pane, maxName)), Closed: p.Closed, PID: p.ID.PID, Group: p.Group,
		Name: cleanText(p.Name, maxName), Args: cleanArgs(p.Args),
		CPUMS: p.CPU.Milliseconds(), Memory: p.Memory, Service: p.Service,
	}
	if !p.Started.IsZero() {
		out.StartedMS = p.Started.UnixMilli()
	}
	return out
}
