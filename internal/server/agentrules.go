package server

import "github.com/castrowithcee/qatlas-crew/internal/api"

func init() {
	methods[api.MethodAgentRules] = handle((*client).agentRules)
	methods[api.MethodAgentReloadRules] = handle((*client).agentReloadRules)
}

func (c *client) agentRules(none) (any, error) {
	out := api.AgentRules{Rules: []api.AgentRule{}}
	for _, r := range c.s.opts.Agents.Rules() {
		out.Rules = append(out.Rules, api.AgentRule{Agent: r.Agent, Source: r.Source.Kind, Version: r.Version,
			Path: r.Source.Path, Warning: r.Warning})
	}
	return out, nil
}

// agentReloadRules reads the rule files again. Panes are looked at anew.
func (c *client) agentReloadRules(none) (any, error) {
	c.s.opts.Agents.Reload()
	return c.agentRules(none{})
}
