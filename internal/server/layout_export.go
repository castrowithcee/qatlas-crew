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
		if !leftOut(t) {
			out.Root = &api.LayoutStack{Tabs: []api.LayoutTerminal{c.s.describeTab(t)}}
		}
	} else {
		return nil, fmt.Errorf("%w: space or tab %q", state.ErrNotFound, truncate(string(p.ID), 64))
	}
	if out.Root == nil {
		return nil, invalid("a layout leaves out diffs and what belongs to another space, and there is nothing else")
	}
	if err := checkLayout(out); err != nil {
		return nil, err
	}
	return out, nil
}

// leftOut reports a tab that no layout has: a mirror, one for the folder of an agent of another space, or a diff, which
// is what a client has chosen.
func leftOut(t *state.Tab) bool {
	return t.Kind == state.KindMirror || t.Kind == state.KindDiff || t.Away
}

// describe turns the stacks of a space below n into their layout, nil if all their tabs
// are leftOut. The caller holds s.mu.
func (s *Server) describe(sp *state.Space, n *state.Node) *api.LayoutStack {
	out := &api.LayoutStack{}
	if n.Stack == "" {
		out.Direction, out.Ratio = api.Right, n.Ratio
		if n.Axis == state.Column {
			out.Direction = api.Down
		}
		out.First, out.Second = s.describe(sp, n.First), s.describe(sp, n.Second)
		switch {
		case out.First == nil:
			return out.Second
		case out.Second == nil:
			return out.First
		}
		return out
	}
	for _, t := range sp.StackTabs(n.Stack) {
		if !leftOut(t) {
			out.Tabs = append(out.Tabs, s.describeTab(t))
		}
	}
	if len(out.Tabs) == 0 {
		return nil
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
