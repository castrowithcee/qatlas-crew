package state

import "slices"

// remember puts the pane c is at before the others it has used. What the last
// acting client has used is what the session keeps.
func (s *Session) remember(c *client) {
	p := c.focus[c.tab]
	if p == "" {
		return
	}
	if len(c.recent) == 0 || c.recent[0] != p {
		rest := slices.DeleteFunc(c.recent, func(id ID) bool { return id == p })
		c.recent = slices.Insert(rest, 0, p)
	}
	if c.id == s.lastActive {
		s.Recent = slices.Clone(c.recent)
	}
}

// resume puts a new client where the panes of Recent say the last one was.
// Panes that no longer exist are passed over.
func (s *Session) resume(c *client) {
	for _, pane := range slices.Backward(s.Recent) {
		if sp, t, err := s.FindPane(pane); err == nil {
			c.tab, c.active[sp.ID], c.focus[t.ID] = t.ID, t.ID, pane
		}
	}
	// A zoomed pane is the only one in sight, so it has the focus.
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			if t.Zoomed != "" {
				c.focus[t.ID] = t.Zoomed
			}
		}
	}
	c.recent = slices.Clone(s.Recent)
}

// lastTab returns the tab of sp that c viewed last, else its first one.
func (c *client) lastTab(sp *Space) ID {
	if last := c.active[sp.ID]; slices.ContainsFunc(sp.Tabs, func(t *Tab) bool { return t.ID == last }) {
		return last
	}
	return sp.Tabs[0].ID
}

func paneSet(tabs map[ID]*Tab) map[ID]bool {
	set := map[ID]bool{}
	for _, t := range tabs {
		for _, id := range t.PaneIDs() {
			set[id] = true
		}
	}
	return set
}

// keepPanes drops from list what is not in panes, and repeats.
func keepPanes(list []ID, panes map[ID]bool) []ID {
	seen := map[ID]bool{}
	return slices.DeleteFunc(list, func(id ID) bool {
		drop := !panes[id] || seen[id]
		seen[id] = true
		return drop
	})
}
