// The rule for the names of agents follows herdr (src/app/agents.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package state

import (
	"fmt"
	"regexp"
)

var (
	agentName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	// likeID is what the name must not look like: an ID or a short form names
	// an object, also one that is gone or still to come.
	likeID = regexp.MustCompile(`^(w[0-9]+|(se|sp|tb|pn|gr)_[a-z0-9]+)$`)
)

// CheckAgentName reports what is wrong with the name of an agent.
func CheckAgentName(name string) error {
	switch {
	case !agentName.MatchString(name):
		return fmt.Errorf("%w: the name of an agent starts with a lowercase letter and has only lowercase letters, "+
			"digits, '-' and '_', at most 32 characters", ErrInvalid)
	case likeID.MatchString(name):
		return fmt.Errorf("%w: the name of an agent must not look like an ID or a short form such as pn_5 or w1", ErrInvalid)
	}
	return nil
}

// NameAgent names the agent of a pane, "" for no name. The name moves with the
// pane and is unique in the session. When the agent is gone, the caller takes
// it away.
func (s *Session) NameAgent(pane ID, name string) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	if name != "" {
		if err := CheckAgentName(name); err != nil {
			return err
		}
		if other := s.AgentPane(name); other != "" && other != pane {
			return fmt.Errorf("%w: pane %q has the agent name", ErrInvalid, other)
		}
	}
	p := t.Pane(pane)
	if p.AgentName == name {
		return nil
	}
	p.AgentName = name
	s.emit(Event{Kind: EvPaneRenamed, Space: sp.ID, Tab: t.ID, Pane: pane})
	return nil
}

// AgentPane returns the pane whose agent has the name, "" for none.
func (s *Session) AgentPane(name string) ID {
	for _, p := range s.namedAgents() {
		if p.AgentName == name {
			return p.ID
		}
	}
	return ""
}

func (s *Session) namedAgents() (out []*Pane) {
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			for _, p := range t.Root.leaves() {
				if p.AgentName != "" {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

func (s *Session) validateAgentNames() (errs []error) {
	seen := map[string]bool{}
	for _, p := range s.namedAgents() {
		if seen[p.AgentName] || CheckAgentName(p.AgentName) != nil {
			errs = append(errs, fmt.Errorf("bad or repeated agent name in pane %s", p.ID))
		}
		seen[p.AgentName] = true
	}
	return errs
}

// dropBadAgentNames takes away what validateAgentNames would refuse.
func (s *Session) dropBadAgentNames() {
	seen := map[string]bool{}
	for _, p := range s.namedAgents() {
		if seen[p.AgentName] || CheckAgentName(p.AgentName) != nil {
			p.AgentName = ""
		}
		seen[p.AgentName] = true
	}
}
