package server

import (
	"context"
	"path/filepath"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func init() {
	methods[api.MethodSentinelStatus] = handle((*client).sentinelStatus)
	methods[api.MethodSentinelPreview] = handle((*client).sentinelPreview)
	methods[api.MethodSentinelEnable] = handle((*client).sentinelEnable)
	methods[api.MethodSentinelDisable] = handle((*client).sentinelDisable)
	methods[api.MethodSentinelNodeDownload] = handle((*client).sentinelNodeDownload)
	methods[api.MethodSentinelNodeRead] = handle((*client).sentinelNodeRead)
	methods[api.MethodSentinelRule] = handle((*client).sentinelRule)
	methods[api.MethodSentinelHint] = handle((*client).sentinelHint)
	methods[api.MethodSentinelCopy] = handle((*client).sentinelCopy)
}

func (c *client) sentinelStatus(none) (any, error) {
	return c.onAgentFiles(func(e integration.Env) (any, error) {
		l, err := c.s.sentinelLayout(e)
		if err != nil {
			return nil, refusal{err}
		}
		s := sentinel.Read(context.Background(), l, e)
		out := api.Sentinel{Enabled: s.Enabled, Problem: errorText(s.Err), Agents: []api.SentinelAgent{},
			Node: api.SentinelNode{Path: s.Node.Path, Version: s.Node.Version, Problem: errorText(s.Node.Err),
				Own: s.Node.Own}}
		if o, ok := sentinel.NodeOffer(l); ok {
			out.Node.Release = &api.SentinelRelease{Version: o.Version, URL: o.URL, Size: o.Size,
				Dir: sentinel.ShortDir(o.Dir, e.Home)}
		}
		if s.Enabled {
			c.s.renewNode(l)
		}
		out.Rules = sentinelRules(sentinel.ReadRules(context.Background(), l))
		if d := c.s.node.read(); d.Running || d.Problem != "" {
			out.Node.Download = &d
		}
		for _, a := range s.Agents {
			out.Agents = append(out.Agents, api.SentinelAgent{ID: a.ID, Name: a.Name, Found: a.Found,
				Protected: a.Protected, Hook: string(a.State), Reason: a.Reason, Unknown: a.Unknown, Note: a.Note})
		}
		return out, nil
	})
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (c *client) sentinelPreview(p api.SentinelPlan) (any, error) {
	return c.sentinelFiles(func(l store.Layout, e integration.Env) ([]integration.Change, error) {
		return sentinel.Preview(context.Background(), l, e, !p.Off)
	})
}

func (c *client) sentinelEnable(none) (any, error) { return c.sentinelSet(true) }

func (c *client) sentinelDisable(none) (any, error) { return c.sentinelSet(false) }

func (c *client) sentinelSet(on bool) (any, error) {
	return c.sentinelFiles(func(l store.Layout, e integration.Env) ([]integration.Change, error) {
		return sentinel.Set(context.Background(), l, e, on)
	})
}

func (c *client) sentinelFiles(fn func(store.Layout, integration.Env) ([]integration.Change, error)) (any, error) {
	return c.changeFiles(func(e integration.Env) ([]integration.Change, error) {
		l, err := c.s.sentinelLayout(e)
		if err != nil {
			return nil, err
		}
		return fn(l, e)
	})
}

// sentinelLayout follows Options.Environ as the hooks of the agents do, so that both belong to one home.
func (s *Server) sentinelLayout(e integration.Env) (store.Layout, error) {
	if s.opts.Environ == nil {
		return store.Home()
	}
	if dir := e.Vars[store.EnvHome]; dir != "" {
		return store.Layout{Root: dir}, nil
	}
	return store.Layout{Root: filepath.Join(e.Home, ".qatlas", "crew")}, nil
}
