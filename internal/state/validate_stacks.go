package state

import "fmt"

// validateStacks checks the stacks of a space and which tabs they hold.
func validateStacks(sp *Space, use func(ID)) (errs []error) {
	if err := checkNode(sp.Root, true); err != nil {
		return []error{fmt.Errorf("stacks of space %s: %w", sp.ID, err)}
	}
	if sp.Cols < 1 || sp.Rows < 1 {
		return []error{fmt.Errorf("space %s has size %dx%d", sp.ID, sp.Cols, sp.Rows)}
	}
	if err := checkCover(sp.Root.tiles(Rect{0, 0, sp.Cols, sp.Rows}, nil), sp.Cols, sp.Rows); err != nil {
		errs = append(errs, fmt.Errorf("stacks of space %s: %w", sp.ID, err))
	}
	if sp.Zoomed && sp.Root.leaf() {
		errs = append(errs, fmt.Errorf("space %s zooms its only stack", sp.ID))
	}
	held := 0
	for _, st := range sp.Stacks() {
		use(st.ID)
		tabs := sp.StackTabs(st.ID)
		if len(tabs) == 0 {
			errs = append(errs, fmt.Errorf("stack %s has no tab", st.ID))
		}
		held += len(tabs)
		for _, t := range tabs {
			if want := *t; want.resize(st.Content, sp.cell) {
				errs = append(errs, fmt.Errorf("tab %s is %dx%d, its stack %dx%d", t.ID, t.Cols, t.Rows, want.Cols, want.Rows))
			}
		}
	}
	if held != len(sp.Tabs) {
		errs = append(errs, fmt.Errorf("space %s has %d tabs and %d in its stacks", sp.ID, len(sp.Tabs), held))
	}
	return errs
}

func (s *Session) validateClients() (errs []error) {
	tabs, stacks := 0, 0
	for _, sp := range s.Spaces {
		all := sp.Stacks()
		tabs, stacks = tabs+len(sp.Tabs), stacks+len(all)
		for _, c := range s.clients {
			errs = append(errs, c.validateIn(sp, all)...)
		}
		if sp.sizeOwner != "" && !s.clients[sp.sizeOwner].owns(sp) {
			errs = append(errs, fmt.Errorf("space %s has a bad size owner %s", sp.ID, sp.sizeOwner))
		}
	}
	for _, c := range s.clients {
		if _, err := s.FindSpace(c.space); err != nil && len(s.Spaces) > 0 {
			errs = append(errs, fmt.Errorf("client %s looks at unknown space %q", c.id, c.space))
		}
		if len(c.stack) != len(s.Spaces) || len(c.active) != stacks || len(c.focus) != tabs {
			errs = append(errs, fmt.Errorf("client %s has %d active stacks, %d active tabs and %d focused panes for %d, %d and %d",
				c.id, len(c.stack), len(c.active), len(c.focus), len(s.Spaces), stacks, tabs))
		}
	}
	return errs
}

func (c *client) owns(sp *Space) bool {
	return c != nil && !c.behind && c.space == sp.ID && c.cols == sp.Cols && c.rows == sp.Rows &&
		c.cell == sp.cell && c.oneTab == sp.OneTab
}

func (c *client) validateIn(sp *Space, stacks []Stack) (errs []error) {
	if !sp.hasStack(c.stack[sp.ID]) {
		errs = append(errs, fmt.Errorf("client %s has no valid stack in space %s", c.id, sp.ID))
	}
	for _, st := range stacks {
		if t := sp.tab(c.active[st.ID]); t == nil || t.Stack != st.ID {
			errs = append(errs, fmt.Errorf("client %s has no valid tab in stack %s", c.id, st.ID))
		}
	}
	for _, t := range sp.Tabs {
		if !t.hasPane(c.focus[t.ID]) {
			errs = append(errs, fmt.Errorf("client %s has no valid focus in tab %s", c.id, t.ID))
		}
	}
	return errs
}
