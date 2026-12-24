package state

// normalize repairs what an operation may have left behind for clients: a
// valid tab, one focused pane in every tab, and a size owner in the foreground
// that still looks at its tab. It is the safety net behind the explicit choices
// of the operations.
func (s *Session) normalize() {
	tabs := map[ID]*Tab{}
	var first *Tab
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			tabs[t.ID] = t
			if first == nil {
				first = t
			}
		}
	}
	panes := paneSet(tabs)
	s.Recent = keepPanes(s.Recent, panes)
	for _, c := range s.clients {
		c.recent = keepPanes(c.recent, panes)
		if tabs[c.tab] == nil {
			c.tab = ""
			if first != nil {
				c.tab = first.ID
			}
		}
		fixFocus(c, tabs)
		s.remember(c)
	}
	for _, t := range tabs {
		if o, ok := s.clients[t.sizeOwner]; !ok || o.behind || o.tab != t.ID {
			t.sizeOwner = ""
		}
	}
}

func fixFocus(c *client, tabs map[ID]*Tab) {
	for id := range c.focus {
		if tabs[id] == nil {
			delete(c.focus, id)
		}
	}
	for sp, t := range c.active {
		if tabs[t] == nil {
			delete(c.active, sp)
		}
	}
	for id, t := range tabs {
		if !t.hasPane(c.focus[id]) {
			c.focus[id] = t.Root.firstLeaf().ID
		}
	}
}
