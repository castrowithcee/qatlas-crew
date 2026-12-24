package server

import (
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func (c *client) paneReportAgent(p api.PaneReportAgent) (any, error) {
	r := agent.SessionReport{
		Source: p.Source, Agent: p.Agent, ID: p.SessionID, Path: p.SessionPath,
		Seq: p.Seq, Start: p.Start, State: agent.State(p.State), Resume: p.Resume,
	}
	if err := r.Check(); err != nil {
		return nil, invalid("%v", err)
	}
	target := c.s.pane(p.Pane)
	if target == nil {
		return nil, fmt.Errorf("%w: pane %q", state.ErrNotFound, truncate(string(p.Pane), 64))
	}
	target.reportAgent(r)
	return nil, nil
}

// reportAgent takes what an integration says about the agent of the pane.
func (p *pane) reportAgent(r agent.SessionReport) {
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	if term == nil {
		return
	}
	var running, behind bool
	known := func(t *agent.Tracker) { running, behind = t.Running(r.Agent), t.Behind() }
	p.withAgent(known)
	if behind { // the report may come from another process in front, whose look ends the one behind
		p.lookAtFront(term, time.Now(), p.outputs.Load())
		p.withAgent(known)
	}
	if !running { // a hook at the start of an agent can be ahead of the watcher
		p.lookAtFront(term, time.Now(), p.outputs.Load())
	}
	p.withAgent(func(t *agent.Tracker) { t.Report(time.Now(), r) })
}

// session returns the agent session of the pane, nil for none.
func (p *pane) session() (s *state.AgentSession) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return p.tracker.Session()
}

func (c *client) paneClearAgentAuthority(p api.PaneClearAgent) (any, error) {
	return nil, c.releaseAgent(p.Pane, p.Source, "", p.Seq)
}

func (c *client) paneReleaseAgent(p api.PaneReleaseAgent) (any, error) {
	if p.Source == "" || p.Agent == "" {
		return nil, invalid("release needs a source and an agent")
	}
	return nil, c.releaseAgent(p.Pane, p.Source, p.Agent, p.Seq)
}

func (c *client) releaseAgent(id state.ID, source, name string, seq uint64) error {
	target := c.s.pane(id)
	if target == nil {
		return fmt.Errorf("%w: pane %q", state.ErrNotFound, truncate(string(id), 64))
	}
	target.withAgent(func(t *agent.Tracker) { t.Release(time.Now(), source, name, seq) })
	return nil
}
