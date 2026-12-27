package state

// normalize repairs what an operation may have left behind for clients: a
// valid space, one active stack in every space, one active tab in every stack,
// one focused pane in every tab, and a size owner in the foreground that still
// looks at its space. It is the safety net behind the explicit choices
// of the operations.
func (s *Session) normalize() {
	tabs := map[ID]*Tab{}
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			tabs[t.ID] = t
		}
	}
	panes := paneSet(tabs)
	s.Recent = keepPanes(s.Recent, panes)
	for _, c := range s.clients {
		c.recent = keepPanes(c.recent, panes)
		s.fixPlace(c)
		fixFocus(c, tabs)
		s.remember(c)
	}
	for _, sp := range s.Spaces {
		if o, ok := s.clients[sp.sizeOwner]; !ok || o.behind || o.space != sp.ID {
			sp.sizeOwner = ""
		}
	}
}

func (s *Session) fixPlace(c *client) {
	if _, err := s.FindSpace(c.space); err != nil {
		c.space = ""
		if len(s.Spaces) > 0 {
			c.space = s.Spaces[0].ID
		}
	}
	stack, active := map[ID]ID{}, map[ID]ID{}
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs { // the first tab of a stack unless another one is active
			if active[t.Stack] == "" || c.active[t.Stack] == t.ID {
				active[t.Stack] = t.ID
			}
		}
		if stack[sp.ID] = c.stack[sp.ID]; !sp.hasStack(stack[sp.ID]) {
			stack[sp.ID] = sp.Root.firstLeaf()
		}
	}
	c.stack, c.active = stack, active
}

func fixFocus(c *client, tabs map[ID]*Tab) {
	for id := range c.focus {
		if tabs[id] == nil {
			delete(c.focus, id)
		}
	}
	for id, t := range tabs {
		if !t.hasPane(c.focus[id]) {
			c.focus[id] = t.Root.firstLeaf()
		}
	}
}
