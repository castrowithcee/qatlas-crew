// The destinations of a move and the refusal to move out of or into a zoomed
// tab follow herdr (src/app/api/panes.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package state

import "fmt"

// Move says where MovePane takes a pane: next to Target in Tab, onto a new tab
// of Space, or with NewSpace onto a new space. Exactly one of the three is set.
type Move struct {
	Tab, Space ID
	NewSpace   bool
	Target     ID        // pane of Tab to split, "" for the one focused there
	Side       Direction // of Target, 0 means Right
	Ratio      float64   // share of the moved pane, 0 means half
	Name       string    // of the new tab or space
	TabName    string    // of the tab of the new space
	Client     ClientID  // whose focus follows the pane, "" for none
}

// MovePane takes a pane to another place and keeps its ID. A tab or space it
// leaves empty is removed. A move that is refused changes nothing.
func (s *Session) MovePane(pane ID, m Move) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	if err := s.checkMove(t, m); err != nil {
		return err
	}
	p := t.Pane(pane)
	at, to := s.place(sp, t, p, m)
	switch {
	case !t.Root.leaf():
		s.unsplit(sp, t, pane)
		s.emit(Event{Kind: EvLayoutChanged, Space: sp.ID, Tab: t.ID})
	case len(sp.Tabs) > 1:
		s.dropTab(sp, t)
	default:
		s.dropSpace(sp)
	}
	s.emit(Event{Kind: EvPaneMoved, Space: at.ID, Tab: to.ID, Pane: pane})
	if m.Client != "" {
		return s.FocusPane(m.Client, pane)
	}
	s.normalize()
	return nil
}

func (s *Session) checkMove(from *Tab, m Move) error {
	if m.Client != "" {
		if _, err := s.client(m.Client); err != nil {
			return err
		}
	}
	n := b2i(m.Tab != "") + b2i(m.Space != "") + b2i(m.NewSpace)
	switch {
	case n != 1:
		return fmt.Errorf("%w: a pane moves to a tab, a new tab or a new space", ErrInvalid)
	case m.Tab == "" && (m.Target != "" || m.Side != 0 || m.Ratio != 0):
		return fmt.Errorf("%w: only a move into a tab has a pane, side and ratio", ErrInvalid)
	case m.Tab != "" && m.Name != "" || !m.NewSpace && m.TabName != "":
		return fmt.Errorf("%w: only a new tab or space takes a name", ErrInvalid)
	case from.Zoomed != "":
		return fmt.Errorf("%w: the tab of the pane is zoomed", ErrInvalid)
	case m.Space != "":
		_, err := s.FindSpace(m.Space)
		return err
	case m.NewSpace:
		return nil
	}
	return s.checkTarget(from, m)
}

func (s *Session) checkTarget(from *Tab, m Move) error {
	_, to, err := s.FindTab(m.Tab)
	switch {
	case err != nil:
		return err
	case to == from:
		return fmt.Errorf("%w: the pane is in that tab already", ErrInvalid)
	case to.Zoomed != "":
		return fmt.Errorf("%w: the target tab is zoomed", ErrInvalid)
	case m.Target != "" && !to.hasPane(m.Target):
		return fmt.Errorf("%w: pane %q is not in tab %q", ErrNotFound, m.Target, m.Tab)
	case m.Side != 0 && !m.Side.valid():
		return fmt.Errorf("%w: direction %d", ErrInvalid, m.Side)
	}
	return nil
}

// place puts p where a checked move says, while it is still in tab from too.
func (s *Session) place(sp *Space, from *Tab, p *Pane, m Move) (*Space, *Tab) {
	if m.Tab != "" {
		at, to, _ := s.FindTab(m.Tab)
		leaf, _ := findLeaf(to.Root, nil, s.targetPane(to, m))
		side, ratio := m.Side, m.Ratio
		if side == 0 {
			side = Right
		}
		if ratio == 0 {
			ratio = 0.5
		}
		splitLeaf(leaf, p, side, ratio)
		s.emit(Event{Kind: EvLayoutChanged, Space: at.ID, Tab: to.ID})
		return at, to
	}
	at, name, group := sp, m.Name, from.Group
	if m.NewSpace {
		at = &Space{ID: s.newID(prefixSpace), Name: defaultName(m.Name, len(s.Spaces)+1),
			AutoName: m.Name == "", Host: sp.Host}
		s.Spaces = append(s.Spaces, at)
		s.emit(Event{Kind: EvSpaceCreated, Space: at.ID})
		name, group = m.TabName, ""
	} else if m.Space != sp.ID {
		at, _ = s.FindSpace(m.Space)
		group = ""
	}
	to := s.putTab(at, name, group)
	to.Root = &Node{Pane: p}
	// The size of the tab it leaves, so that the program is not resized twice.
	to.Cols, to.Rows, to.cell = from.Cols, from.Rows, from.cell
	return at, to
}

func (s *Session) targetPane(t *Tab, m Move) ID {
	if m.Target != "" {
		return m.Target
	}
	for _, id := range []ClientID{m.Client, s.lastActive} {
		if c, ok := s.clients[id]; ok && t.hasPane(c.focus[t.ID]) {
			return c.focus[t.ID]
		}
	}
	return t.Root.firstLeaf().ID
}
