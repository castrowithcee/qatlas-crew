package server

import (
	"math"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodStackList] = handle((*client).stackList)
	methods[api.MethodStackSplit] = handle((*client).stackSplit)
	methods[api.MethodStackFocus] = onView(func(s *state.Session, v state.ClientID, id state.ID) error {
		return s.SelectStack(v, id)
	})
	methods[api.MethodStackFocusLast] = handle((*client).stackFocusLast)
	methods[api.MethodStackSwap] = handle((*client).stackSwap)
	methods[api.MethodStackZoom] = handle((*client).stackZoom)
	methods[api.MethodStackMoveTab] = handle((*client).stackMoveTab)
	methods[api.MethodStackSplitTab] = handle((*client).stackSplitTab)
	methods[api.MethodStackResize] = handle((*client).stackResize)
	methods[api.MethodStackEven] = handle((*client).stackEven)
}

func (c *client) stackList(p api.StackList) (any, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	s := c.s.session
	viewer, _ := c.viewer() // "" without one
	space := p.Space
	if space == "" {
		space = s.LastSpace(viewer)
	}
	sp, err := s.FindSpace(space)
	if err != nil {
		return nil, err
	}
	out := api.Stacks{Space: sp.ID, Stacks: []api.StackInfo{}}
	for _, st := range sp.Stacks() {
		info := api.StackInfo{ID: st.ID, X: st.Rect.X, Y: st.Rect.Y, Cols: st.Rect.W, Rows: st.Rect.H,
			Active: s.ActiveStack(viewer, sp.ID) == st.ID, Tab: s.ActiveTab(viewer, st.ID), Tabs: []state.ID{}}
		for _, t := range sp.StackTabs(st.ID) {
			info.Tabs = append(info.Tabs, t.ID)
		}
		out.Stacks = append(out.Stacks, info)
	}
	return out, nil
}

// stackSpace returns the space of a stack, which must be space if one is named.
func (c *client) stackSpace(stack, space state.ID) (state.ID, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	sp, err := c.s.session.FindStack(stack)
	if err != nil {
		return "", err
	}
	if space != "" && space != sp.ID {
		return "", invalid("the stack is in another space")
	}
	return sp.ID, nil
}

// stackSource is the pane a new stack beside stack starts from, and the worktree
// group of its tab. Both are empty if there is no such stack.
func (c *client) stackSource(stack state.ID) (pane, group state.ID) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	s := c.s.session
	sp, err := s.FindStack(stack)
	if err != nil {
		return "", ""
	}
	viewer, _ := c.viewer()
	tabs := sp.StackTabs(stack)
	t := tabs[0]
	for _, other := range tabs {
		if other.ID == s.ActiveTab(viewer, stack) {
			t = other
		}
	}
	if pane, err = s.FocusedPane(viewer, t.ID); err != nil {
		pane = t.PaneIDs()[0]
	}
	return pane, t.Group
}

func checkShare(ratio float64) error {
	if math.IsNaN(ratio) || ratio < 0 || ratio > 1 {
		return invalid("ratio %g", ratio)
	}
	return nil
}

func (c *client) stackSplit(p api.StackSplit) (any, error) {
	d, err := direction(p.Direction)
	if err != nil {
		return nil, err
	}
	if err := checkShare(p.Ratio); err != nil {
		return nil, err
	}
	if err := checkName(p.Name); err != nil {
		return nil, err
	}
	pane, group := c.stackSource(p.Stack)
	res, err := c.create(c.splitLaunch(p.Launch, pane), p.Focus, func(s *state.Session) (*state.Tab, state.ID, error) {
		id, err := s.SplitStack(p.Stack, d, p.Ratio, p.Name, group)
		if err != nil {
			return nil, "", err
		}
		_, t, err := s.FindTab(id)
		if err != nil {
			return nil, "", err
		}
		return t, t.PaneIDs()[0], nil
	})
	if err != nil {
		return nil, err
	}
	made := res.(api.Created)
	out := api.StackCreated{Space: made.Space, Tab: made.Tab, Pane: made.Pane}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if _, t, err := c.s.session.FindTab(made.Tab); err == nil {
		out.Stack = t.Stack
	}
	return out, nil
}

func (c *client) stackFocusLast(none) (any, error) {
	return c.change(func(s *state.Session) error {
		viewer, err := c.viewer()
		if err != nil {
			return err
		}
		return s.SelectLastStack(viewer)
	})
}

func (c *client) stackSwap(p api.StackSwap) (any, error) {
	return c.change(func(s *state.Session) error { return s.SwapStacks(p.Stack, p.With) })
}

func (c *client) stackZoom(p api.StackZoom) (any, error) {
	return c.change(func(s *state.Session) error {
		on := p.Mode == api.ZoomOn
		if p.Mode == "" || p.Mode == api.ZoomToggle {
			sp, err := s.FindSpace(p.Space)
			if err != nil {
				return err
			}
			on = !sp.Zoomed
		}
		return s.ZoomStacks(p.Space, on)
	})
}

func (c *client) stackMoveTab(p api.StackMoveTab) (any, error) {
	if p.Index < 0 {
		return nil, invalid("index %d", p.Index)
	}
	return c.change(func(s *state.Session) error { return s.MoveTabTo(p.Tab, p.Stack, p.Index) })
}

func (c *client) stackSplitTab(p api.StackSplitTab) (any, error) {
	d, err := direction(p.Direction)
	if err != nil {
		return nil, err
	}
	if err := checkShare(p.Ratio); err != nil {
		return nil, err
	}
	var out api.StackCreated
	_, err = c.change(func(s *state.Session) error {
		if err := s.MoveTabBeside(p.Tab, p.Stack, d, p.Ratio); err != nil {
			return err
		}
		sp, t, err := s.FindTab(p.Tab)
		if err != nil {
			return err
		}
		out = api.StackCreated{Space: sp.ID, Stack: t.Stack, Tab: t.ID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *client) stackResize(p api.StackRatio) (any, error) {
	d, err := direction(p.Side)
	if err != nil {
		return nil, err
	}
	if err := checkShare(p.Ratio); err != nil {
		return nil, err
	}
	return c.change(func(s *state.Session) error { return s.SetStackBorder(p.Stack, d, p.Ratio) })
}

func (c *client) stackEven(p api.StackEven) (any, error) {
	var d state.Direction
	if p.Side != "" {
		var err error
		if d, err = direction(p.Side); err != nil {
			return nil, err
		}
	}
	return c.change(func(s *state.Session) error { return s.EvenStacks(p.Stack, d) })
}
