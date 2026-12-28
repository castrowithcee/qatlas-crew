package server

import (
	"context"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func sentinelRules(r sentinel.Rules) api.SentinelRules {
	out := api.SentinelRules{Hint: r.Hint, Tests: rulebook(r.Tests), Problem: r.Problem}
	for _, b := range r.Own {
		out.Own = append(out.Own, rulebook(b))
	}
	return out
}

func rulebook(b sentinel.Rulebook) api.SentinelRulebook {
	return api.SentinelRulebook{Name: b.Name, Path: b.Path, On: b.On, Problem: b.Problem, Note: b.Note}
}

func (c *client) sentinelRule(p api.SentinelRuleSwitch) (any, error) {
	return c.onRules(func(l store.Layout) (any, error) {
		b, err := sentinel.SetRule(context.Background(), l, p.Name, p.On)
		return rulebook(b), err
	})
}

func (c *client) sentinelHint(p api.SentinelHint) (any, error) {
	return c.onRules(func(l store.Layout) (any, error) {
		hint, err := sentinel.SetHint(l, p.Hint)
		return api.SentinelHint{Hint: hint}, err
	})
}

func (c *client) sentinelCopy(none) (any, error) {
	return c.onRules(func(l store.Layout) (any, error) {
		b, err := sentinel.CopyTests(l)
		return rulebook(b), err
	})
}

// onRules runs fn on the rules of Sentinel, one change at a time.
func (c *client) onRules(fn func(store.Layout) (any, error)) (any, error) {
	return c.onAgentFiles(func(e integration.Env) (any, error) {
		l, err := c.s.sentinelLayout(e)
		if err != nil {
			return nil, refusal{err}
		}
		out, err := fn(l)
		if err != nil {
			return nil, refusal{err}
		}
		return out, nil
	})
}
