package server

import (
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodCloseCheck] = handle((*client).closeCheck)
}

// closeCheck answers later: looking at programs can take a while.
func (c *client) closeCheck(p api.Target) (any, error) {
	pane, err := c.s.paneOf(p.ID)
	switch {
	case err != nil:
		return nil, err
	case pane == nil: // nothing ends with the tab
		return api.CloseCheck{}, nil
	}
	return deferred(func() (any, error) {
		name, known := c.s.runningIn(pane)
		out := api.CloseCheck{Unknown: !known}
		if known && name != "" {
			out.Programs = []string{name}
		}
		out.Detached = c.s.detached(pane)
		out.EndsDetached = c.s.endsDetached(runtime.GOOS)
		return out, nil
	}), nil
}

// endsDetached says which detached processes closing ends by itself on goos.
func (s *Server) endsDetached(goos string) string {
	switch {
	case goos == "windows": // the job object of a pane holds all its processes
		return api.EndsAll
	case s.settings != nil && s.settings.Config().Tabs.EndLeftovers:
		return api.EndsOthers
	}
	return ""
}

// detached are the processes that left the terminal of the pane. A failed search
// finds none: the check must not fail because of it.
func (s *Server) detached(p *pane) []api.Leftover {
	found, _ := s.leftovers(map[state.ID]*pane{p.id: p})
	// The other panes are not in that map, so theirs count as closed.
	return slices.DeleteFunc(found, func(l api.Leftover) bool { return l.Closed || l.Pane != p.id })
}

// paneOf returns the pane that is or is in what id names, a tab or a pane. It is nil for
// a tab without a terminal.
func (s *Server) paneOf(id state.ID) (*pane, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, tab, err := s.session.FindTab(id)
	if err != nil {
		_, tab, err = s.session.FindPane(id)
	}
	if err != nil {
		return nil, state.ErrNotFound
	}
	return s.panes[tab.Pane.ID], nil
}

// runningIn names what closing the pane would end, "" for nothing. known is
// false if that cannot be told.
func (s *Server) runningIn(p *pane) (name string, known bool) {
	p.inMu.Lock()
	term, ready := p.term, p.ready
	p.inMu.Unlock()
	if term == nil {
		return "", ready // a program that failed to start ends nothing
	}
	name, known = busyIn(term, s.opts.Agents)
	if info, _ := p.about(); name != "" && info.Agent != "" {
		name = info.Agent
	}
	return cleanText(name, maxName), known
}

// idle reports a shell that waits for a command, and what a prompt keeps
// running next to it: gitstatusd belongs to a common theme of zsh.
func idle(p pty.Process) bool {
	return agent.IdleShell(p) || strings.HasPrefix(p.Name, "gitstatusd")
}

// busyIn looks at the foreground job and at everything else in the terminal.
// Shells that wait for a command do not count.
func busyIn(term pty.Terminal, c *agent.Catalog) (name string, known bool) {
	job, err := term.ForegroundJob()
	if err != nil {
		return "", false
	}
	others, err := term.Others()
	if err != nil {
		return "", false
	}
	busy := slices.DeleteFunc(slices.Concat(job, others), idle)
	if len(busy) == 0 {
		return "", true
	}
	if id := c.Identify(busy...); id != "" {
		return id, true
	}
	return busy[0].Name, busy[0].Name != ""
}
