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
	dir   string   // of a tab without a terminal that names none
	group state.ID // worktree group of the new tabs
	each  map[state.ID]launch
	out   api.LayoutApplied
	shown map[state.Content]int // the tab that shows it, by its place
	again map[int]state.Content // further ones, which are left out
}

func (c *client) layoutApply(raw json.RawMessage) (any, error) {
	p, err := decodeLayoutApply(raw)
	if err != nil {
		return nil, err
	}
	b := &layoutBuild{from: c.layoutDefault(p.Tab), each: map[state.ID]launch{},
		shown: map[state.Content]int{}, again: map[int]state.Content{}}
	if b.dir = b.from.Dir; b.dir == "" {
		b.dir = c.s.newDir("")
	}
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
	var from, group state.ID
	at := replaced
	if at == "" {
		at = c.focused()
	}
	c.s.mu.Lock()
	if _, t, err := c.s.session.FindTab(at); err == nil {
		from = t.Key()
		if replaced != "" {
			group = t.Group
		}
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
	sp, old, err := b.find(p)
	if err != nil {
		return err
	}
	if plan, err = b.leaveOut(plan, sp, old); err != nil {
		return err
	}
	first := plan.firstStack()
	stack, err := b.begin(p, sp, old, first)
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
	for at, content := range b.again {
		b.out.Tabs[at] = b.out.Tabs[b.shown[content]]
	}
	if p.Focus {
		_, t, err := b.s.FindTab(b.out.Tabs[0])
		if err != nil {
			return err
		}
		return b.s.FocusPane(viewer, t.Key())
	}
	return nil
}

// find returns the space the layout goes to, nil for a new one, and the tab that is to
// be replaced, if any.
func (b *layoutBuild) find(p api.LayoutApply) (sp *state.Space, old *state.Tab, err error) {
	switch {
	case p.Tab != "":
		if sp, old, err = b.s.FindTab(p.Tab); err == nil {
			b.group = old.Group
		}
	case p.Space != "":
		sp, err = b.s.FindSpace(p.Space)
	}
	return sp, old, err
}

// leaveOut takes from the plan what the space can have only once and has already, or
// gets twice: an exported space may have had it for a worktree group too.
func (b *layoutBuild) leaveOut(plan *layoutPlan, sp *state.Space, old *state.Tab) (*layoutPlan, error) {
	var err error
	plan = plan.keep(func(t plannedTab) bool {
		if t.Kind == state.KindTerminal {
			return true
		}
		if sp != nil {
			if open := sp.ShowingSame(b.content(t), b.group); open != nil {
				if open == old {
					err = invalid("the layout has a tab with %s, as the one it is to replace", t.Kind)
				}
				b.out.Tabs[t.at] = open.ID
				return false
			}
		}
		same := b.content(t).Same()
		if _, ok := b.shown[same]; ok {
			b.again[t.at] = same
			return false
		}
		b.shown[same] = t.at
		return true
	})
	if err == nil && plan == nil {
		err = invalid("the space has all tabs of the layout already")
	}
	return plan, err
}

// begin makes the first tab of the first stack where the layout goes, and returns
// its stack.
func (b *layoutBuild) begin(p api.LayoutApply, sp *state.Space, old *state.Tab, first *layoutPlan) (stack state.ID, err error) {
	t := &first.tabs[0]
	var id state.ID
	switch {
	case old != nil:
		if t.Name == "" && t.Kind == state.KindTerminal {
			t.Name = old.Name
		}
		b.out.Space = sp.ID
		id, err = b.newTab(old.Stack, *t)
	case sp != nil:
		b.out.Space = sp.ID
		id, err = b.newTab("", *t)
	case t.Kind != state.KindTerminal:
		b.out.Space, id, err = b.s.NewSpaceOf(b.content(*t), p.Layout.Name)
	default: // it comes with a tab
		b.out.Space = b.s.NewSpace(p.Layout.Name, "")
		if sp, err = b.s.FindSpace(b.out.Space); err == nil {
			id = sp.Tabs[0].ID
		}
	}
	if err == nil && p.NewSpace {
		err = b.s.RenameTab(id, t.Name)
	}
	if err != nil {
		return "", err
	}
	return b.made(id, *t)
}

// newTab makes a tab in a stack, "" for the active one.
func (b *layoutBuild) newTab(stack state.ID, t plannedTab) (state.ID, error) {
	switch {
	case t.Kind != state.KindTerminal:
		return b.s.NewTabOf(b.content(t), b.out.Space, stack, t.Name, b.group)
	case stack == "":
		return b.s.NewTab(b.out.Space, t.Name, b.group)
	}
	return b.s.NewTabIn(stack, t.Name, b.group)
}

// content is what a tab without a terminal shows. The folder of a worktree group is fixed, but not that of a file.
func (b *layoutBuild) content(t plannedTab) state.Content {
	dir := t.Dir
	if dir == "" || b.group != "" && t.Kind != state.KindFile {
		dir = b.dir
	}
	return state.Content{Kind: t.Kind, Dir: dir, Path: t.Path}
}

// made notes a new tab, names its pane and returns its stack.
func (b *layoutBuild) made(id state.ID, t plannedTab) (state.ID, error) {
	_, tab, err := b.s.FindTab(id)
	if err != nil {
		return "", err
	}
	b.out.Tabs[t.at] = id
	if t.Kind != state.KindTerminal {
		return tab.Stack, nil
	}
	pane := tab.Pane.ID
	l := launch{Launch: api.Launch{Command: t.Command, Dir: t.Dir, Env: t.Env}}
	if t.Dir == "" {
		l.Dir, l.inheritedDir = b.from.Dir, b.from.inheritedDir
	}
	b.each[pane], b.out.Panes[t.at] = l, pane
	if t.PaneName == "" {
		return tab.Stack, nil
	}
	return tab.Stack, b.s.RenamePane(pane, t.PaneName)
}

// fill makes what is missing of n in a stack that has the first tab of it.
func (b *layoutBuild) fill(stack state.ID, n *layoutPlan) error {
	if n.direction == "" {
		for _, t := range n.tabs[1:] {
			id, err := b.newTab(stack, t)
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
	id, err := b.split(stack, directions[n.direction], t)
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

// split makes a tab in a new stack beside another one.
func (b *layoutBuild) split(stack state.ID, d state.Direction, t plannedTab) (state.ID, error) {
	if t.Kind == state.KindTerminal {
		return b.s.SplitStack(stack, d, 0, t.Name, b.group)
	}
	id, err := b.newTab(stack, t)
	if err != nil {
		return "", err
	}
	return id, b.s.MoveTabBeside(id, stack, d, 0)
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
