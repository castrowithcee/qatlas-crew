// Finding an agent by its target and reading and driving it follow herdr
// (src/app/terminal_targets.rs, src/app/api/agents.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// Lines of an agent read, as herdr bounds them.
	recentAgentLines = 80
	maxAgentLines    = 1000
)

var (
	errUnknownAgent   = errors.New("no such agent")
	errAmbiguousAgent = errors.New("the target names several agents")
)

func init() {
	methods[api.MethodAgentList] = handle((*client).agentList)
	methods[api.MethodAgentGet] = handle((*client).agentGet)
	methods[api.MethodAgentFocus] = handle((*client).agentFocus)
	methods[api.MethodAgentRead] = handle((*client).agentRead)
	methods[api.MethodAgentSendKeys] = handle((*client).agentSendKeys)
	methods[api.MethodAgentExplain] = handle((*client).agentExplain)
	errorCodes = append(errorCodes, []struct {
		err  error
		code string
	}{{errUnknownAgent, api.CodeNotFound}, {errAmbiguousAgent, api.CodeAmbiguous}}...)
}

// foundAgent is a pane with an agent, as it was when it was looked for.
type foundAgent struct {
	pane *pane
	info api.AgentInfo
	runs uint64 // pane.agentRuns, another value means another agent
}

// agents lists the panes with an agent in the order of the session, as c sees
// them. The caller holds s.mu.
func (s *Server) agents(c *client) []foundAgent {
	var focused state.ID
	if v, err := c.viewer(); err == nil {
		if view, err := s.session.View(v); err == nil {
			focused = view.Pane
		}
	}
	var out []foundAgent
	for _, sp := range s.session.Spaces {
		for _, t := range sp.Tabs {
			for _, id := range t.PaneIDs() {
				p := s.panes[id]
				if p == nil {
					continue
				}
				info := s.paneFor(c, p)
				if info.Agent == "" {
					continue
				}
				name := t.Pane(id).AgentName
				p.infoMu.Lock()
				runs := p.agentRuns
				if !p.named() {
					name = ""
				}
				p.infoMu.Unlock()
				out = append(out, foundAgent{pane: p, runs: runs, info: api.AgentInfo{
					Pane: id, Short: s.session.Short(id), Name: t.Pane(id).Name, AgentName: name, Agent: info.Agent,
					Status: info.AgentStatus, Space: sp.ID, Tab: t.ID, Focused: id == focused,
					Dir: info.Dir, Title: info.Title,
				}})
			}
		}
	}
	return out
}

// findAgent returns the agent that target names: by the ID or short form of its
// pane, else by its own name or that of the pane, else by the id of the agent.
func (c *client) findAgent(target string) (foundAgent, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	all := c.s.agents(c)
	id, _ := c.s.session.Resolve(target) // "" matches no pane
	for _, match := range []func(api.AgentInfo) bool{
		func(a api.AgentInfo) bool { return a.Pane == id },
		func(a api.AgentInfo) bool { return target != "" && a.AgentName == target },
		func(a api.AgentInfo) bool { return target != "" && a.Name == target },
		func(a api.AgentInfo) bool { return a.Agent == target },
	} {
		var hits []foundAgent
		for _, a := range all {
			if match(a.info) {
				hits = append(hits, a)
			}
		}
		switch {
		case len(hits) == 1:
			return hits[0], nil
		case len(hits) > 1:
			return foundAgent{}, ambiguous(target, hits)
		}
	}
	return foundAgent{}, fmt.Errorf("%w: %q", errUnknownAgent, truncate(target, 64))
}

func ambiguous(target string, hits []foundAgent) error {
	var list []string
	for _, h := range hits {
		list = append(list, fmt.Sprintf("%s (%s, %s)", h.info.Short, h.info.Agent, h.info.Status))
	}
	return fmt.Errorf("%w: %q is %s", errAmbiguousAgent, truncate(target, 64), strings.Join(list, ", "))
}

func (c *client) agentList(none) (any, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	out := api.Agents{Agents: []api.AgentInfo{}}
	for _, a := range c.s.agents(c) {
		out.Agents = append(out.Agents, a.info)
	}
	return out, nil
}

func (c *client) agentGet(p api.AgentTarget) (any, error) {
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	return a.info, nil
}

func (c *client) agentFocus(p api.AgentTarget) (any, error) {
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	err = c.s.update(launch{}, func() error {
		v, err := c.viewer()
		if err != nil {
			return err
		}
		return c.s.session.FocusPane(v, a.info.Pane)
	})
	if err != nil {
		return nil, err
	}
	return c.agentGet(api.AgentTarget{Target: string(a.info.Pane)})
}

func (c *client) agentRead(p api.AgentRead) (any, error) {
	read := api.PaneRead{Source: api.SourceHistory, Lines: p.Lines}
	switch p.Source {
	case "", api.AgentSourceRecent:
	case api.AgentSourceRecentUnwrapped:
		read.Unwrap = true
	case api.AgentSourceDetection:
		return c.readDetection(p)
	case api.AgentSourceVisible:
		read.Source = api.SourceScreen
	default:
		return nil, invalid("unknown source")
	}
	if read.Lines == 0 && read.Source == api.SourceHistory {
		read.Lines = recentAgentLines
	}
	read.Lines = min(read.Lines, maxAgentLines)
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	read.Pane = a.info.Pane
	return c.paneRead(read)
}

// readDetection returns what the rules look at, all of it without Lines.
func (c *client) readDetection(p api.AgentRead) (any, error) {
	if p.Lines < 0 {
		return nil, invalid("negative number of lines")
	}
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	in, position, err := a.pane.detection()
	if err != nil {
		return nil, err
	}
	lines := min(p.Lines, maxAgentLines)
	res := api.PaneText{Position: position}
	res.Text, res.Truncated = lastText(in.Screen, lines, maxReadText)
	if lines > 0 && strings.Count(in.Screen, "\n") >= lines {
		res.Truncated = true
	}
	return res, nil
}

// detection returns what the rules look at. While a client has scrolled back
// or the program holds its screen, it is the screen at the end of the output.
func (p *pane) detection() (in agent.Input, position uint64, err error) {
	in, ok := p.agentInput()
	p.mu.Lock()
	defer p.mu.Unlock()
	position = p.auto.log.end()
	switch {
	case ok:
	case p.emu != nil:
		text, err := p.emu.NewText(false)
		if err != nil {
			return in, 0, err
		}
		in = agent.Input{Screen: plainText(text), OSCTitle: p.signals.Title, OSCProgress: p.signals.Progress}
	case p.auto.gone:
		return in, 0, errNotRunning
	}
	return in, position, nil
}

func (c *client) agentExplain(p api.AgentTarget) (any, error) {
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	in, _, err := a.pane.detection()
	if err != nil {
		return nil, err
	}
	a.pane.infoMu.Lock()
	defer a.pane.infoMu.Unlock()
	res := api.AgentDetection{Agent: a.pane.info.Agent, State: a.pane.info.AgentStatus,
		Screen: in.Screen, Title: in.OSCTitle, Progress: in.OSCProgress}
	switch self, hooks := a.pane.tracker.ScreenSkipped(); {
	case self:
		res.Skipped = api.SkipSelfReport
	case hooks:
		res.Skipped = api.SkipHooks
	}
	return res, nil
}

func (c *client) agentSendKeys(p api.AgentSendKeys) (any, error) {
	if len(p.Keys) == 0 {
		return nil, invalid("no keys")
	}
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	return c.paneKey(api.PaneKey{Pane: a.info.Pane, Key: p.Keys[0], More: p.Keys[1:]})
}
