package server

import (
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
	ids, panes, err := c.s.panesOf(p.ID)
	if err != nil {
		return nil, err
	}
	return deferred(func() (any, error) {
		var out api.CloseCheck
		for i := range ids {
			name, known := "", false
			if panes[i] != nil {
				name, known = c.s.runningIn(panes[i])
			}
			switch {
			case !known:
				out.Unknown = true
			case name != "":
				out.Programs = append(out.Programs, name)
			}
		}
		return out, nil
	}), nil
}

// panesOf returns the panes of a tab, or the one pane id names.
func (s *Server) panesOf(id state.ID) (ids []state.ID, panes []*pane, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, tab, err := s.session.FindTab(id); err == nil {
		ids = tab.PaneIDs()
	} else if slices.ContainsFunc(s.session.Spaces, func(sp *state.Space) bool {
		return slices.ContainsFunc(sp.Tabs, func(t *state.Tab) bool { return t.Pane(id) != nil })
	}) {
		ids = []state.ID{id}
	} else {
		return nil, nil, state.ErrNotFound
	}
	for _, id := range ids {
		panes = append(panes, s.panes[id])
	}
	return ids, panes, nil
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
