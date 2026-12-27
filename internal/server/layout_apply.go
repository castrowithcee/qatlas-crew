package server

import (
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// layoutBuild is one application of a layout. It runs under Server.mu, so that
// no program starts before the whole tree stands.
type layoutBuild struct {
	s    *state.Session
	from launch // of a pane that names no directory
	each map[state.ID]launch
	out  api.LayoutApplied
}

func (c *client) layoutApply(raw json.RawMessage) (any, error) {
	p, err := decodeLayoutApply(raw)
	if err != nil {
		return nil, err
	}
	b := &layoutBuild{from: c.layoutDefault(p.Tab), each: map[state.ID]launch{}}
	script := false
	err = c.s.update(launch{each: b.each}, func() error {
		script = !c.attached
		b.s = c.s.session
		return c.build(b, p)
	})
	if script && err == nil {
		for _, id := range b.out.Panes {
			if pn := c.s.pane(id); pn != nil {
				pn.markCreated()
			}
		}
	}
	return b.out, err
}

// layoutDefault is where panes without a directory start: that of the focused
// pane, or if a tab is replaced, of a pane of it.
func (c *client) layoutDefault(replaced state.ID) launch {
	from, group := c.focused(), state.ID("")
	c.s.mu.Lock()
	if _, t, err := c.s.session.FindTab(replaced); err == nil {
		group = t.Group
		if ids := t.PaneIDs(); !slices.Contains(ids, from) {
			from = ids[0]
		}
	}
	c.s.mu.Unlock()
	l := c.inherit(api.Launch{}, from)
	if dir := c.groupDir(group, ""); dir != "" {
		l.Dir, l.inheritedDir = dir, true
	}
	return l
}

// build makes the tabs. Everything that can fail is looked up before the first
// change, so that a refusal changes nothing.
func (c *client) build(b *layoutBuild, p api.LayoutApply) error {
	var viewer state.ClientID
	if p.Focus {
		v, err := c.viewer()
		if err != nil {
			return err
		}
		viewer = v
	}
	var old *state.Tab
	var sp *state.Space
	var err error
	switch {
	case p.Tab != "":
		sp, old, err = b.s.FindTab(p.Tab)
	case p.Space != "":
		sp, err = b.s.FindSpace(p.Space)
	default:
		sp, err = b.s.FindSpace(b.s.NewSpace(p.Layout.Name, ""))
	}
	if err != nil {
		return err
	}
	b.out.Space = sp.ID
	for i := range p.Layout.Tabs {
		if err := b.tab(sp, old, p.NewSpace && i == 0, p.Layout.Tabs[i]); err != nil {
			return err
		}
	}
	if old != nil {
		// Right before the old one, so that closing that shows the new one.
		if err := b.s.MoveTab(b.out.Tabs[0], sp.ID, slices.Index(sp.Tabs, old)); err != nil {
			return err
		}
		if err := b.s.CloseTab(old.ID); err != nil {
			return err
		}
	}
	if p.Focus {
		return b.s.FocusPane(viewer, b.out.Panes[0])
	}
	return nil
}

// tab adds one tab of a layout to sp. A new space comes with a first tab, which
// is used instead.
func (b *layoutBuild) tab(sp *state.Space, old *state.Tab, first bool, lt api.LayoutTab) error {
	name, group, stack := lt.Name, state.ID(""), state.ID("")
	if old != nil {
		stack = old.Stack
		group = old.Group
		if name == "" {
			name = old.Name
		}
	}
	var id state.ID
	var err error
	if first {
		id = sp.Tabs[0].ID
		if name != "" {
			err = b.s.RenameTab(id, name)
		}
	} else if stack != "" {
		id, err = b.s.NewTabIn(stack, name, group)
	} else {
		id, err = b.s.NewTab(sp.ID, name, group)
	}
	if err != nil {
		return err
	}
	_, t, err := b.s.FindTab(id)
	if err != nil {
		return err
	}
	b.out.Tabs = append(b.out.Tabs, id)
	return b.fill(t.PaneIDs()[0], &lt.Root)
}

// fill splits pane into what n describes.
func (b *layoutBuild) fill(pane state.ID, n *api.LayoutNode) error {
	if n.Direction == "" {
		l := launch{Launch: api.Launch{Command: n.Command, Dir: n.Dir, Env: n.Env}}
		if n.Dir == "" {
			l.Dir, l.inheritedDir = b.from.Dir, b.from.inheritedDir
		}
		b.each[pane] = l
		b.out.Panes = append(b.out.Panes, pane)
		if n.Name == "" {
			return nil
		}
		return b.s.RenamePane(pane, n.Name)
	}
	second, err := b.s.SplitPane(pane, directions[n.Direction], 0)
	if err != nil {
		return err
	}
	if err := b.s.SetRatio(pane, n.Ratio); err != nil { // exactly, not as the share of the other one
		return err
	}
	if err := b.fill(pane, n.First); err != nil {
		return err
	}
	return b.fill(second, n.Second)
}
