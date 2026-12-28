package server

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodLeftoverList] = handle((*client).leftoverList)
	methods[api.MethodLeftoverEnd] = handle((*client).leftoverEnd)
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

// leftoverEnd answers later: ending goes through stages.
func (c *client) leftoverEnd(p api.LeftoverEnd) (any, error) {
	switch {
	case p.All == (len(p.IDs) > 0):
		return nil, invalid("name processes by ids, or all of them")
	case len(p.Panes) > 0 && !p.All:
		return nil, invalid("panes go with all")
	}
	return deferred(func() (any, error) {
		found, err := c.s.searchLeftovers(c.s.terminals())
		if err != nil {
			return nil, err
		}
		picked, err := pickLeftovers(found, p)
		if err != nil {
			return nil, err
		}
		ended, left := endLeftovers(picked)
		c.s.sweepSoon()
		return api.LeftoverEnded{Ended: wireLeftovers(ended), Left: wireLeftovers(left)}, nil
	}), nil
}

// pickLeftovers takes from what the search found, never anything else.
func pickLeftovers(found []pty.Leftover, p api.LeftoverEnd) ([]pty.Leftover, error) {
	if p.All {
		return slices.DeleteFunc(found, func(l pty.Leftover) bool {
			return l.Service != "" || len(p.Panes) > 0 && !slices.Contains(p.Panes, state.ID(l.Pane))
		}), nil
	}
	byID := make(map[string]pty.Leftover, len(found))
	for _, one := range found {
		byID[leftoverID(one.ID)] = one
	}
	var out []pty.Leftover
	for _, id := range p.IDs {
		one, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("%w: no leftover process %q", state.ErrNotFound, truncate(id, 64))
		}
		delete(byID, id) // named twice
		out = append(out, one)
	}
	return out, nil
}

func endLeftovers(picked []pty.Leftover) (ended, left []pty.Leftover) {
	left = pty.EndLeftovers(picked)
	ended = slices.DeleteFunc(slices.Clone(picked), func(p pty.Leftover) bool {
		return slices.ContainsFunc(left, func(l pty.Leftover) bool { return l.ID == p.ID })
	})
	return ended, left
}

// leftBehind looks after panes were closed. The caller holds s.mu.
func (s *Server) leftBehind(closed []*pane, by *client) {
	if len(closed) == 0 || s.opts.Session == "" {
		return
	}
	// Whoever closes in a window has been asked there, so only other closes are told.
	asked := by != nil && by.attached
	exited := false
	for _, p := range closed {
		s.temps.dying[p.id] = true
		exited = exited || slices.Contains(s.exited, p.id)
	}
	s.paneWork.Add(1)
	go s.afterClose(closed, asked, exited)
}

// afterClose waits for the programs of the panes to end, ends what detached from
// them if the settings say so, tells once if something is left, and removes
// their temporary folders.
func (s *Server) afterClose(closed []*pane, asked, exited bool) {
	defer s.paneWork.Done()
	defer s.guard("leftover processes")
	ids := map[state.ID]*pane{}
	for _, p := range closed {
		<-p.gone
		ids[p.id] = nil
		s.mu.Lock()
		delete(s.temps.dying, p.id)
		s.mu.Unlock()
	}
	defer s.sweepClosed(slices.Collect(maps.Keys(ids)), exited)
	end := s.settings != nil && s.settings.Config().Tabs.EndLeftovers
	if asked && !end {
		return
	}
	found, err := s.searchLeftovers(s.terminals())
	if err != nil {
		s.log.Warn("looking for leftover processes failed", "err", cause(err))
		return
	}
	// Known services are meant to stay: they are neither ended nor told.
	found = slices.DeleteFunc(found, func(l pty.Leftover) bool {
		_, of := ids[state.ID(l.Pane)]
		return !of || l.Service != ""
	})
	if end {
		_, found = endLeftovers(found)
	}
	if asked || len(found) == 0 {
		return
	}
	_ = s.update(launch{}, func() error { // fails only during a stop
		s.session.NoteLeftovers(state.ID(found[0].Pane))
		return nil
	})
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
	found, err := s.searchLeftovers(open)
	return wireLeftovers(found), err
}

func (s *Server) searchLeftovers(open map[state.ID]*pane) ([]pty.Leftover, error) {
	if s.opts.Session == "" { // nothing could be told apart from other sessions
		return nil, nil
	}
	others := make(map[string][]pty.ProcessID, len(open))
	for id, p := range open {
		others[string(id)] = otherIDs(p)
	}
	return pty.Leftovers(s.opts.Session, others)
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

// leftoverID tells a process from a later one with its pid.
func leftoverID(id pty.ProcessID) string {
	return strconv.Itoa(id.PID) + "-" + strconv.FormatUint(id.Start, 10)
}

func wireLeftovers(found []pty.Leftover) []api.Leftover {
	out := []api.Leftover{}
	for _, one := range found {
		out = append(out, wireLeftover(one))
	}
	return out
}

func wireLeftover(p pty.Leftover) api.Leftover {
	out := api.Leftover{
		ID:   leftoverID(p.ID),
		Pane: state.ID(cleanText(p.Pane, maxName)), Closed: p.Closed, PID: p.ID.PID, Group: p.Group,
		Name: cleanText(p.Name, maxName), Args: cleanArgs(p.Args),
		CPUMS: p.CPU.Milliseconds(), Memory: p.Memory, Service: p.Service,
	}
	if !p.Started.IsZero() {
		out.StartedMS = p.Started.UnixMilli()
	}
	return out
}
