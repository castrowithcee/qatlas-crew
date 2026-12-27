package server

import (
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// layoutBuild is one application of a layout. It runs under Server.mu, so that
// no program starts before all of it stands.
type layoutBuild struct {
	s     *state.Session
	from  launch   // of a pane that names no directory
	group state.ID // worktree group of the new tabs
	each  map[state.ID]launch
	out   api.LayoutApplied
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
// pane, or if a tab is replaced, of its pane.
func (c *client) layoutDefault(replaced state.ID) launch {
	from, group := c.focused(), state.ID("")
	c.s.mu.Lock()
	if _, t, err := c.s.session.FindTab(replaced); err == nil {
		group = t.Group
		from = t.PaneIDs()[0]
	}
	c.s.mu.Unlock()
	l := c.inherit(api.Launch{}, from)
	if dir := c.groupDir(group, ""); dir != "" {
		l.Dir, l.inheritedDir = dir, true
	}
	return l
}

// build makes the stacks and tabs. Everything that can fail is looked up before the
// first change, so that a refusal changes nothing.
func (c *client) build(b *layoutBuild, p api.LayoutApply) error {
	var viewer state.ClientID
	if p.Focus {
		v, err := c.viewer()
		if err != nil {
			return err
		}
		viewer = v
	}
	plan, count := planLayout(p.Layout)
	b.out.Tabs, b.out.Panes = make([]state.ID, count), make([]state.ID, count)
	first := plan.firstStack()
	stack, old, err := b.begin(p, first)
	if err != nil {
		return err
	}
	if err := b.fill(stack, plan); err != nil {
		return err
	}
	if old != nil {
		if err := b.replace(old, first); err != nil {
			return err
		}
	}
	if p.Focus {
		return b.s.FocusPane(viewer, b.out.Panes[0])
	}
	return nil
}

// begin makes the first tab of the first stack where the layout goes, and returns
// its stack and the tab that is to be replaced, if any.
func (b *layoutBuild) begin(p api.LayoutApply, first *layoutPlan) (stack state.ID, old *state.Tab, err error) {
	t := &first.tabs[0]
	var sp *state.Space
	var id state.ID
	switch {
	case p.Tab != "":
		if sp, old, err = b.s.FindTab(p.Tab); err != nil {
			return "", nil, err
		}
		if t.Name == "" {
			t.Name = old.Name
		}
		b.group = old.Group
		id, err = b.s.NewTabIn(old.Stack, t.Name, b.group)
	case p.Space != "":
		if sp, err = b.s.FindSpace(p.Space); err == nil {
			id, err = b.s.NewTab(sp.ID, t.Name, "")
		}
	default: // it comes with a tab
		if sp, err = b.s.FindSpace(b.s.NewSpace(p.Layout.Name, "")); err == nil {
			id = sp.Tabs[0].ID
			err = b.s.RenameTab(id, t.Name)
		}
	}
	if err != nil {
		return "", nil, err
	}
	b.out.Space = sp.ID
	stack, err = b.made(id, *t)
	return stack, old, err
}

// made notes a new tab, names its pane and returns its stack.
func (b *layoutBuild) made(id state.ID, t plannedTab) (state.ID, error) {
	_, tab, err := b.s.FindTab(id)
	if err != nil {
		return "", err
	}
	pane := tab.PaneIDs()[0]
	l := launch{Launch: api.Launch{Command: t.Command, Dir: t.Dir, Env: t.Env}}
	if t.Dir == "" {
		l.Dir, l.inheritedDir = b.from.Dir, b.from.inheritedDir
	}
	b.each[pane], b.out.Tabs[t.at], b.out.Panes[t.at] = l, id, pane
	if t.PaneName == "" {
		return tab.Stack, nil
	}
	return tab.Stack, b.s.RenamePane(pane, t.PaneName)
}

// fill makes what is missing of n in a stack that has the first tab of it.
func (b *layoutBuild) fill(stack state.ID, n *layoutPlan) error {
	if n.direction == "" {
		for _, t := range n.tabs[1:] {
			id, err := b.s.NewTabIn(stack, t.Name, b.group)
			if err != nil {
				return err
			}
			if _, err := b.made(id, t); err != nil {
				return err
			}
		}
		return nil
	}
	t := n.second.firstStack().tabs[0]
	id, err := b.s.SplitStack(stack, directions[n.direction], 0, t.Name, b.group)
	if err != nil {
		return err
	}
	second, err := b.made(id, t)
	if err != nil {
		return err
	}
	if err := b.s.SetStackRatio(stack, n.ratio); err != nil { // exactly, not as the share of the other one
		return err
	}
	if err := b.fill(stack, n.first); err != nil {
		return err
	}
	return b.fill(second, n.second)
}

// replace closes a tab and puts the tabs of the first stack in its place, the first
// one before it, so that closing it shows that one.
func (b *layoutBuild) replace(old *state.Tab, first *layoutPlan) error {
	sp, _, err := b.s.FindTab(old.ID)
	if err != nil {
		return err
	}
	at := slices.Index(sp.Tabs, old)
	for i, t := range first.tabs {
		if i > 0 {
			at++
		}
		if err := b.s.MoveTab(b.out.Tabs[t.at], sp.ID, at+min(i, 1)); err != nil {
			return err
		}
	}
	return b.s.CloseTab(old.ID)
}
