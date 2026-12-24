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
	var tabs []*state.Tab
	if sp, err := c.s.session.FindSpace(p.ID); err == nil {
		out.Name, tabs = sp.Name, sp.Tabs
	} else if _, t, err := c.s.session.FindTab(p.ID); err == nil {
		tabs = []*state.Tab{t}
	} else {
		return nil, fmt.Errorf("%w: space or tab %q", state.ErrNotFound, truncate(string(p.ID), 64))
	}
	for _, t := range tabs {
		out.Tabs = append(out.Tabs, api.LayoutTab{Name: t.Name, Root: *c.s.describe(t.Root)})
	}
	if err := checkLayout(out); err != nil {
		return nil, err
	}
	return out, nil
}

// describe turns a split tree into its layout. The command is the one the pane
// was started with, never what runs in it now. The caller holds s.mu.
func (s *Server) describe(n *state.Node) *api.LayoutNode {
	if n.Pane == nil {
		direction := api.Right
		if n.Axis == state.Column {
			direction = api.Down
		}
		// A split made from the other side may miss a limit by a rounding error.
		ratio := min(max(n.Ratio, state.MinRatio), state.MaxRatio)
		return &api.LayoutNode{Direction: direction, Ratio: ratio, First: s.describe(n.First), Second: s.describe(n.Second)}
	}
	out := &api.LayoutNode{Name: n.Pane.Name}
	if p := s.panes[n.Pane.ID]; p != nil {
		out.Command = p.launch.Command
		if dir := p.lastDir(); validDir(dir) {
			out.Dir = dir
		}
	}
	return out
}
