package server

import (
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	maxDraftOwner  = 256
	maxDraftOwners = 64
)

var (
	errDraft       = errors.New("a client holds text for the agent")
	errDraftUnsure = errors.New("a client does not say whether it holds text for the agent")
)

func init() { methods[api.MethodPromptDrafts] = handle((*client).promptDrafts) }

// drafts are the panes for which a client holds text, guarded by Server.mu.
type drafts struct {
	owner string // empty until the client has said anything
	panes []state.ID
}

func (c *client) promptDrafts(p api.PromptDrafts) (any, error) {
	if p.Client == "" || len(p.Before) >= maxDraftOwners ||
		slices.ContainsFunc(append([]string{p.Client}, p.Before...), func(s string) bool { return len(s) > maxDraftOwner }) {
		return nil, invalid("name of the client")
	}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if !c.attached {
		return nil, errNotAttached
	}
	for _, owner := range append([]string{p.Client}, p.Before...) {
		delete(c.s.telling.lost, owner)
	}
	known := slices.DeleteFunc(slices.Clone(p.Panes), func(id state.ID) bool { return c.s.panes[id] == nil })
	c.drafts = drafts{owner: p.Client, panes: known}
	return nil, nil
}

// loseDrafts remembers the text of a client whose connection ends. Nobody knows whether the client does too, so the text
// counts until its owner connects again and says otherwise, or the agent is gone.
func (c *client) loseDrafts() {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if !c.attached || len(c.drafts.panes) == 0 {
		return
	}
	lost := map[*pane]uint64{}
	for _, id := range c.drafts.panes {
		if p := c.s.panes[id]; p != nil {
			_, lost[p] = p.agentRun()
		}
	}
	c.s.telling.lost[c.drafts.owner] = lost
}

// noDraft checks that certainly no client holds text for the agent that runs in p.
func (s *Server) noDraft(p *pane) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.panes[p.id] != p {
		return errWorkGone
	}
	for c := range s.clients {
		switch {
		case !c.attached || c.terminal != nil:
		case !c.conn.Agreed().Has(proto.CapLargeTell) || c.drafts.owner == "":
			return errDraftUnsure
		case slices.Contains(c.drafts.panes, p.id):
			return errDraft
		}
	}
	for owner, panes := range s.telling.lost {
		for at, was := range panes {
			if _, now := at.agentRun(); now != was || s.panes[at.id] != at {
				delete(panes, at)
			}
		}
		if len(panes) == 0 {
			delete(s.telling.lost, owner)
		} else if _, ok := panes[p]; ok {
			return errDraft
		}
	}
	return nil
}
