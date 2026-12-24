// What ends a wait for the status of an agent follows herdr (src/api/wait.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"errors"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

var errAgentEnded = errors.New("the agent is no longer running in the pane")

func init() {
	methods[api.MethodAgentWait] = handle((*client).agentWait)
	errorCodes = append(errorCodes, struct {
		err  error
		code string
	}{errAgentEnded, api.CodeAgentEnded})
}

// agentWait is one wait for a status. The pane tells it about every change as
// it happens, so that no status is too short to be seen. Its fields after wake
// are guarded by pane.infoMu once it has begun.
type agentWait struct {
	until []string
	runs  uint64        // pane.agentRuns of the agent waited for
	wake  chan struct{} // capacity 1

	// unmoved is set until the agent works or asks, if nothing before counts.
	unmoved bool

	hit   string // the status that ended the wait
	ended bool   // the agent is gone
	// The agent came to rest: whether that is idle or done is decided by the
	// waiting goroutine, which may look at the views. finished is that of the
	// pane then, resting that nothing else has happened since.
	rested, resting bool
	finished        uint64
}

func (w *agentWait) wants(status string) bool { return slices.Contains(w.until, status) }

// observe takes a state of the agent. The caller holds pane.infoMu.
func (w *agentWait) observe(info api.Pane, finished, runs uint64) {
	if w.hit != "" || w.ended {
		return
	}
	w.unmoved = w.unmoved && info.AgentStatus != api.AgentWorking && info.AgentStatus != api.AgentBlocked
	switch {
	case runs != w.runs || info.Agent == "":
		w.ended = true
	case w.unmoved:
		return
	case info.AgentStatus == api.AgentIdle:
		w.rested, w.resting, w.finished = true, true, finished
	case w.wants(info.AgentStatus):
		w.hit = info.AgentStatus
	default:
		w.resting = false
	}
	poke(w.wake)
}

// observeAgent tells the waits about the agent. The caller holds p.infoMu.
func (p *pane) observeAgent() {
	for w := range p.agentWaits {
		w.observe(p.info, p.finished, p.agentRuns)
	}
}

// wakeAgentWaits makes the waits decide again whether a resting agent is done.
func (p *pane) wakeAgentWaits() {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	for w := range p.agentWaits {
		poke(w.wake)
	}
}

// begin registers the wait and takes the state as it is.
func (w *agentWait) begin(p *pane) error {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if p.agentRuns != w.runs || p.info.Agent == "" {
		return errAgentEnded
	}
	if p.agentWaits == nil {
		p.agentWaits = map[*agentWait]struct{}{}
	}
	p.agentWaits[w] = struct{}{}
	w.observe(p.info, p.finished, p.agentRuns)
	return nil
}

// still reports that the agent has neither worked nor asked since w began.
func (w *agentWait) still(p *pane) bool {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return w.unmoved
}

func (w *agentWait) finish(p *pane) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	delete(p.agentWaits, w)
}

// viewed reports that a client has the pane in front of it, or one has had it
// since the agent came to rest for the given time.
func (s *Server) viewed(p *pane, finished uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.seen >= finished {
		return true
	}
	for c := range s.clients {
		if slices.Contains(s.visible(c), p.id) {
			return true
		}
	}
	return false
}

// look returns the status that ends the wait, "" for none yet, and whether the
// agent is gone.
func (w *agentWait) look(s *Server, p *pane) (hit string, ended bool) {
	p.infoMu.Lock()
	hit, ended, rested, finished := w.hit, w.ended, w.rested, w.finished
	p.infoMu.Unlock()
	if hit != "" || !rested {
		return hit, ended
	}
	status := api.AgentIdle
	if !s.viewed(p, finished) {
		status = api.AgentDone
	}
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	switch {
	case w.hit != "":
	case w.wants(status):
		w.hit = status
	case !w.resting:
		w.rested = false // it went on without ever having had a wanted status
	}
	return w.hit, w.ended
}

// newAgentWait checks what a wait is asked for. until is empty for the statuses
// in which an agent has nothing more to do.
func newAgentWait(until []string, timeoutMS int64) (*agentWait, error) {
	if timeoutMS < 0 || timeoutMS > maxTimeout {
		return nil, invalid("timeout out of range")
	}
	if len(until) == 0 {
		until = []string{api.AgentIdle, api.AgentDone, api.AgentBlocked}
	}
	for _, status := range until {
		if api.MoreUrgent("", status) == "" {
			return nil, invalid("unknown status")
		}
	}
	return &agentWait{until: until, wake: make(chan struct{}, 1)}, nil
}

// after returns the end of a timeout in milliseconds, nil without one.
func after(timeoutMS int64) <-chan time.Time {
	if timeoutMS == 0 {
		return nil
	}
	return time.After(time.Duration(timeoutMS) * time.Millisecond)
}

func (c *client) agentWait(p api.AgentWait) (any, error) {
	w, err := newAgentWait(p.Until, p.TimeoutMS)
	if err != nil {
		return nil, err
	}
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	if c.waits.Add(1) > maxWaits {
		c.waits.Add(-1)
		return nil, invalid("too many waits on one connection")
	}
	w.runs = a.runs
	if err := w.begin(a.pane); err != nil {
		c.waits.Add(-1)
		return nil, err
	}
	timeout := after(p.TimeoutMS)
	return deferred(func() (any, error) {
		defer c.waits.Add(-1)
		defer w.finish(a.pane)
		return c.awaitAgent(w, a, timeout, nil)
	}), nil
}

// awaitAgent waits until the status is there, the agent is gone, the time is up
// or the connection ends. An agent that has to move first has until stalled.
func (c *client) awaitAgent(w *agentWait, a foundAgent, timeout, stalled <-chan time.Time) (any, error) {
	late, closed, still := false, false, false
	for {
		hit, ended := w.look(c.s, a.pane)
		switch {
		case hit != "":
			return c.matchedAgent(a, hit), nil
		case ended || closed:
			return nil, errAgentEnded
		case late:
			return nil, errTimeout
		case still && w.still(a.pane):
			return nil, errPromptStalled
		}
		select {
		case <-w.wake:
		case <-timeout:
			late = true // one more look
		case <-stalled:
			still = true // one more look
		case <-a.pane.quit:
			closed = true // one more look
		case <-c.done:
			return nil, errAgentEnded // nobody hears this
		}
	}
}

// matchedAgent returns the agent with the status that ended the wait, which it
// may have left again.
func (c *client) matchedAgent(a foundAgent, status string) api.AgentInfo {
	info := c.agentNow(a)
	info.Status = status
	return info
}

// agentNow returns the agent as it is now, or as it was if it is gone.
func (c *client) agentNow(a foundAgent) api.AgentInfo {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	for _, now := range c.s.agents(c) {
		if now.pane == a.pane && now.runs == a.runs {
			return now.info
		}
	}
	return a.info
}
