// When an agent loses its name follows herdr (src/terminal/state.rs,
// src/app/agents.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var (
	errNameTaken     = errors.New("the name is taken")
	errAgentNotReady = errors.New("the agent is not ready")
)

func init() {
	methods[api.MethodAgentRename] = handle((*client).agentRename)
	errorCodes = append(errorCodes, []struct {
		err  error
		code string
	}{{errNameTaken, api.CodeNameTaken}, {errAgentNotReady, api.CodeAgentNotReady}}...)
}

// naming ties the name that the session keeps for the agent of a pane to that
// agent, so that no other one gets it. It is guarded by pane.infoMu.
type naming struct {
	run      uint64 // pane.agentRuns of the agent, 0 for none
	starting bool   // agent.start waits for the agent
	// waits is set while an agent of an earlier server has not been found yet.
	waits bool
}

// named reports whether the agent the name was given to is still there. The
// caller holds p.infoMu.
func (p *pane) named() bool {
	n := p.naming
	return n.starting || n.waits || n.run != 0 && n.run == p.agentRuns
}

// followName gives the agent that was found the name it had under an earlier
// server. The caller holds p.infoMu.
func (p *pane) followName(found string) {
	if p.naming.waits && found != "" && found != agent.OtherAgent {
		p.naming = naming{run: p.agentRuns}
	}
}

// agentLost says that no agent of an earlier server runs in the pane any more.
func (p *pane) agentLost() {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if p.naming.waits {
		p.naming.waits = false
		poke(p.changed)
	}
}

func (p *pane) setNaming(n naming) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	p.naming = n
}

// dropOldName takes the name away from a pane whose agent is gone. The caller
// holds s.mu.
func (s *Server) dropOldName(id state.ID) {
	p := s.panes[id]
	if p == nil {
		return
	}
	p.infoMu.Lock()
	named := p.named()
	p.infoMu.Unlock()
	if !named {
		_ = s.session.NameAgent(id, "")
	}
}

// nameAgent names the agent of a pane. The caller holds s.mu and says next
// which agent it is.
func (s *Server) nameAgent(id state.ID, name string) error {
	if name != "" {
		if err := state.CheckAgentName(name); err != nil {
			return err
		}
		if other := s.session.AgentPane(name); other != "" && other != id {
			s.dropOldName(other)
		}
		if other := s.session.AgentPane(name); other != "" && other != id {
			return fmt.Errorf("%w: %s is the agent in %s", errNameTaken, name, s.session.Short(other))
		}
	}
	return s.session.NameAgent(id, name)
}

func (c *client) agentRename(p api.AgentRename) (any, error) {
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	err = c.s.update(launch{}, func() error {
		if c.s.panes[a.info.Pane] != a.pane {
			return errAgentEnded
		}
		a.pane.infoMu.Lock()
		starting, same := a.pane.naming.starting, a.pane.agentRuns == a.runs
		a.pane.infoMu.Unlock()
		switch {
		case starting:
			return fmt.Errorf("%w: it is starting, name it after that", errAgentNotReady)
		case !same:
			return errAgentEnded
		}
		if err := c.s.nameAgent(a.info.Pane, p.Name); err != nil {
			return err
		}
		a.pane.setNaming(naming{run: a.runs})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return c.agentGet(api.AgentTarget{Target: string(a.info.Pane)})
}
