package state

import (
	"fmt"
	"slices"
)

// A mirror is a tab that shows the terminal of a tab in another space. The pane stays
// where it is, the mirror only names it. It ends with the pane, while closing it changes
// nothing there. A space has at most one mirror of a pane and none of its own panes.
//
// A terminal has one size, that of the place where a client acted last: its own tab or a
// mirror, see Pane.Place.

// Terminal is the pane whose terminal the tab shows, "" without one. For a mirror that
// is a pane of another space, so what goes through all panes looks at Pane instead.
func (t *Tab) Terminal() ID {
	if t.Kind == KindMirror {
		return t.Of
	}
	return t.Pane.ID
}

// ShowingPane returns the tab of a space with the terminal of a pane, its own or a
// mirror, nil without one.
func (sp *Space) ShowingPane(pane ID) *Tab {
	if i := slices.IndexFunc(sp.Tabs, func(t *Tab) bool { return pane != "" && t.Terminal() == pane }); i >= 0 {
		return sp.Tabs[i]
	}
	return nil
}

// TabFor returns the tab where a client has a pane: the one in the space it looks at,
// else that of the pane itself.
func (s *Session) TabFor(id ClientID, pane ID) (*Space, *Tab, error) {
	home, own, err := s.FindPane(pane)
	if c := s.clients[id]; err == nil && c != nil {
		if sp, err := s.FindSpace(c.space); err == nil {
			if t := sp.ShowingPane(pane); t != nil {
				return sp, t, nil
			}
		}
	}
	return home, own, err
}

func (s *Session) checkMirror(sp *Space, pane ID) error {
	home, _, err := s.FindPane(pane)
	switch {
	case err != nil:
		return err
	case home == sp:
		return fmt.Errorf("%w: pane %q is in this space already, a mirror shows one of another space", ErrInvalid, pane)
	case sp.ShowingPane(pane) != nil:
		return fmt.Errorf("%w: tab %q mirrors this pane already", ErrInvalid, sp.ShowingPane(pane).ID)
	}
	return nil
}

// endMirrors closes the mirrors of the terminal of a tab that has gone, and the spaces
// that had nothing else.
func (s *Session) endMirrors(of *Tab) {
	if of.Kind != KindTerminal {
		return
	}
	for _, sp := range slices.Clone(s.Spaces) {
		if t := sp.ShowingPane(of.Pane.ID); t == nil {
			continue
		} else if len(sp.Tabs) == 1 {
			s.dropSpace(sp)
		} else {
			s.dropTab(sp, t)
		}
	}
}

// meetMirror takes the mirror of t out of a space that t moves to, nil without one.
// Clients that look at it are to follow t. The stack it was in may be empty then.
func (s *Session) meetMirror(dst *Space, t *Tab) (mirror *Tab, follow []*client) {
	if mirror = dst.ShowingPane(t.Pane.ID); mirror == nil || mirror == t {
		return nil, nil
	}
	for _, c := range s.clients {
		if c.tab() == mirror.ID {
			follow = append(follow, c)
		}
	}
	s.takeTab(dst, mirror)
	for _, o := range dst.Tabs {
		if o.Back == mirror.ID {
			o.Back = t.ID
		}
	}
	s.emit(Event{Kind: EvTabClosed, Space: dst.ID, Tab: mirror.ID, Stack: mirror.Stack})
	return mirror, follow
}

// SizeTab returns the tab whose room decides the size of the terminal of t.
func (s *Session) SizeTab(t *Tab) *Tab {
	if t.Pane.Place != "" {
		if _, m, err := s.FindTab(t.Pane.Place); err == nil && m.Kind == KindMirror && m.Of == t.Pane.ID {
			return m
		}
	}
	return t
}

// TouchPane is Touch for a client that acts on a pane it has in sight, which takes its
// size from there. For any other pane nothing happens.
func (s *Session) TouchPane(id ClientID, pane ID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	tabs, _ := s.ShownTabs(id)
	for _, tab := range tabs {
		if _, t, err := s.FindTab(tab); err == nil && t.Terminal() == pane && pane != "" {
			s.touch(c)
			s.sizeAt(c, t)
		}
	}
	return nil
}

// sizeAt has the terminal that a client uses in a tab take its size from there.
func (s *Session) sizeAt(c *client, t *Tab) {
	if t == nil || c.behind {
		return
	}
	if _, own, err := s.FindPane(t.Terminal()); err == nil {
		s.setPlace(own, t)
	}
}

func (s *Session) setPlace(own, at *Tab) {
	place := at.ID
	if at == own {
		place = ""
	}
	if own.Pane.Place == place {
		return
	}
	own.Pane.Place = place
	if sp, _, err := s.FindTab(at.ID); err == nil {
		s.emit(Event{Kind: EvTabResized, Space: sp.ID, Tab: at.ID, Stack: at.Stack})
	}
}

// settlePlaces takes the size of a terminal from another place once nobody has the one
// that decided it in sight: from its own tab, else from a mirror, if somebody sees that.
func (s *Session) settlePlaces() {
	places := map[ID][]*Tab{} // mirrors by pane
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			if t.Kind == KindMirror {
				places[t.Of] = append(places[t.Of], t)
			}
		}
	}
	seen := map[ID]bool{}
	for id, c := range s.clients {
		tabs, _ := s.ShownTabs(id)
		for _, tab := range tabs {
			seen[tab] = seen[tab] || !c.behind
		}
	}
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			if t.Kind != KindTerminal || t.Pane.Place == "" && places[t.Pane.ID] == nil {
				continue
			}
			at := s.SizeTab(t)
			all := append([]*Tab{t}, places[t.Pane.ID]...)
			if i := slices.IndexFunc(all, func(o *Tab) bool { return seen[o.ID] }); i >= 0 && !seen[at.ID] {
				at = all[i]
			}
			s.setPlace(t, at)
		}
	}
}

// dropLostMirrors closes the mirrors of a loaded session that show nothing, or what
// their space shows already.
func (s *Session) dropLostMirrors() {
	for _, sp := range slices.Clone(s.Spaces) {
		for _, t := range slices.Clone(sp.Tabs) {
			if t.Kind != KindMirror {
				continue
			}
			home, _, err := s.FindPane(t.Of)
			if err == nil && home != sp && sp.ShowingPane(t.Of) == t {
				continue
			}
			if len(sp.Tabs) == 1 {
				s.dropSpace(sp)
				break
			}
			s.dropTab(sp, t)
		}
	}
	s.settlePlaces()
}

func (s *Session) validateMirrors() (errs []error) {
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			switch home, _, err := s.FindPane(t.Of); {
			case t.Kind == KindTerminal && t.Pane.Place != "" && s.SizeTab(t) == t:
				errs = append(errs, fmt.Errorf("pane %s has its size from %s, which does not show it", t.Pane.ID, t.Pane.Place))
			case t.Kind != KindMirror:
			case err != nil || home == sp:
				errs = append(errs, fmt.Errorf("tab %s mirrors %q, which is no pane of another space", t.ID, t.Of))
			case t.Group != "":
				errs = append(errs, fmt.Errorf("mirror %s is in group %s", t.ID, t.Group))
			}
		}
	}
	return errs
}

// TabName is Space.TabName, and for a mirror without a name of its own the name of the
// space its pane is in.
func (s *Session) TabName(sp *Space, t *Tab) string {
	if home, _, err := s.FindPane(t.Of); err == nil && t.Kind == KindMirror && t.Name == "" {
		return home.Name
	}
	return sp.TabName(t)
}
