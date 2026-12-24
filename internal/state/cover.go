package state

// Cover is what comes back when a pane that lies over its tab goes. The IDs may
// name panes that no longer exist.
type Cover struct {
	Focus  ID `json:"focus,omitempty"`
	Zoomed ID `json:"zoomed,omitempty"`
}

// CoverTab lays a new pane over the whole tab of a pane and gives it the focus
// of every client there. When it closes, layout, zoom and focus are as before.
func (s *Session) CoverTab(pane ID) (ID, error) {
	_, t, err := s.FindPane(pane)
	if err != nil {
		return "", err
	}
	under := Cover{Focus: pane, Zoomed: t.Zoomed}
	if c := s.clients[s.lastActive]; c != nil && t.hasPane(c.focus[t.ID]) {
		under.Focus = c.focus[t.ID]
	}
	id, err := s.SplitPane(pane, Right, 0)
	if err != nil {
		return "", err
	}
	t.Pane(id).Over = &under
	for _, c := range s.clients {
		if c.under == nil {
			c.under = map[ID]ID{}
		}
		c.under[id] = c.focus[t.ID]
		c.focus[t.ID] = id
	}
	return id, s.ToggleZoom(id)
}

// uncover restores what the pane p of a tab lies over, if it does. It is called
// before the pane goes and reports whether the zoom has changed.
func (s *Session) uncover(t *Tab, p *Pane) bool {
	if p.Over == nil {
		return false
	}
	t.lower(p)
	last := s.clients[s.lastActive]
	inFront := t.Zoomed == p.ID || t.Zoomed == "" && last != nil && last.focus[t.ID] == p.ID
	for _, c := range s.clients {
		c.uncover(t, p)
	}
	if !inFront {
		return false
	}
	before := t.Zoomed
	t.Zoomed = ""
	if t.hasPane(p.Over.Zoomed) {
		t.Zoomed = p.Over.Zoomed
	}
	return t.Zoomed != before
}

// lower lets the panes that lie over p lie over what p does.
func (t *Tab) lower(p *Pane) {
	for _, id := range t.PaneIDs() {
		o := t.Pane(id).Over
		if o == nil || id == p.ID {
			continue
		}
		if o.Zoomed == p.ID {
			o.Zoomed = p.Over.Zoomed
		}
		if o.Focus == p.ID {
			o.Focus = p.Over.Focus
		}
	}
}

// uncover gives c the focus back that it had before p.
func (c *client) uncover(t *Tab, p *Pane) {
	to := c.under[p.ID]
	if to == "" {
		to = p.Over.Focus
	}
	delete(c.under, p.ID)
	for id, focus := range c.under {
		if focus == p.ID {
			c.under[id] = to
		}
	}
	if c.focus[t.ID] == p.ID && t.hasPane(to) {
		c.focus[t.ID] = to
	}
}
