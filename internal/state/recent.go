package state

import "slices"

// remember puts the tab c is at before the others it has used. What the last
// acting client has used is what the session keeps.
func (s *Session) remember(c *client) {
	p := s.key(c)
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

// FocusLast shows the tab a client used before the one it is at, in whatever
// space that is. Without one nothing happens.
func (s *Session) FocusLast(id ClientID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	now := s.key(c)
	i := slices.IndexFunc(c.recent, func(p ID) bool { return p != now })
	if i < 0 {
		return nil
	}
	return s.FocusPane(id, c.recent[i])
}

// resume puts a new client where Recent says the last one was. Tabs that no
// longer exist are passed over.
func (s *Session) resume(c *client) {
	for _, key := range slices.Backward(s.Recent) {
		if sp, t, err := s.FindKey(key); err == nil {
			c.show(sp, t)
		}
	}
	c.recent = slices.Clone(s.Recent)
}

// keepKeys drops from list what is not in keys, and repeats.
func keepKeys(list []ID, keys map[ID]bool) []ID {
	seen := map[ID]bool{}
	return slices.DeleteFunc(list, func(id ID) bool {
		drop := !keys[id] || seen[id]
		seen[id] = true
		return drop
	})
}

// LastPane returns the pane of a space that was used last: that of the tab the
// client id viewed there last or before, without that client the newest of Recent,
// else that of the home tab or the first one. It is empty without the space or a
// terminal in it.
func (s *Session) LastPane(id ClientID, space ID) ID {
	sp, err := s.FindSpace(space)
	if err != nil {
		return ""
	}
	recent := s.Recent
	if c, ok := s.clients[id]; ok {
		if t := sp.tab(c.active[c.stack[sp.ID]]); t != nil && t.Kind == KindTerminal {
			return t.Pane.ID
		}
		recent = c.recent
	}
	for _, pane := range recent {
		if in, _, err := s.FindPane(pane); err == nil && in == sp {
			return pane
		}
	}
	for _, t := range append([]*Tab{sp.HomeTab()}, sp.Tabs...) {
		if t.Kind == KindTerminal {
			return t.Pane.ID
		}
	}
	return ""
}

// LastSpace returns the space used last, in the same order: what the client id
// shows, else that of the newest of Recent, else the first one. It is empty
// without spaces.
func (s *Session) LastSpace(id ClientID) ID {
	keys := s.Recent
	if c, ok := s.clients[id]; ok {
		keys = []ID{s.key(c)}
	}
	for _, key := range keys {
		if sp, _, err := s.FindKey(key); err == nil {
			return sp.ID
		}
	}
	if len(s.Spaces) == 0 {
		return ""
	}
	return s.Spaces[0].ID
}
