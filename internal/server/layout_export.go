package server

import (
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodLayoutExport] = handle((*client).layoutExport)
	methods[api.MethodLayoutApply] = (*client).layoutApply
}

func (c *client) layoutExport(p api.Target) (any, error) {
	c.s.readDirs()
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	out := api.Layout{Format: api.LayoutFormat}
	if sp, err := c.s.session.FindSpace(p.ID); err == nil {
		out.Name, out.Root = sp.Name, c.s.describe(sp, sp.Root)
	} else if _, t, err := c.s.session.FindTab(p.ID); err == nil {
		out.Root = &api.LayoutStack{Tabs: []api.LayoutTerminal{c.s.describeTab(t)}}
	} else {
		return nil, fmt.Errorf("%w: space or tab %q", state.ErrNotFound, truncate(string(p.ID), 64))
	}
	if err := checkLayout(out); err != nil {
		return nil, err
	}
	return out, nil
}

// describe turns the stacks of a space below n into their layout. The caller holds
// s.mu.
func (s *Server) describe(sp *state.Space, n *state.Node) *api.LayoutStack {
	out := &api.LayoutStack{}
	if n.Stack == "" {
		out.Direction, out.Ratio = api.Right, n.Ratio
		if n.Axis == state.Column {
			out.Direction = api.Down
		}
		out.First, out.Second = s.describe(sp, n.First), s.describe(sp, n.Second)
		return out
	}
	for _, t := range sp.StackTabs(n.Stack) {
		out.Tabs = append(out.Tabs, s.describeTab(t))
	}
	return out
}

// describeTab names the command the pane was started with, never what runs in it
// now. The caller holds s.mu.
func (s *Server) describeTab(t *state.Tab) api.LayoutTerminal {
	if t.Kind != state.KindTerminal {
		return api.LayoutTerminal{Kind: t.Kind, Name: t.Name, Dir: t.Dir, Path: t.Path}
	}
	out := api.LayoutTerminal{Name: t.Name, PaneName: t.Pane.Name}
	if p := s.panes[t.Pane.ID]; p != nil {
		out.Command = p.launch.Command
		if dir := p.lastDir(); validDir(dir) {
			out.Dir = dir
		}
	}
	return out
}
