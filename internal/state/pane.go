package state

import "fmt"

// A tab has at most one pane, so what acts on the place of a pane acts on the stack
// of its tab.

// SplitPane opens a new stack on side d of the one a pane is in and returns the
// pane there. ratio is as in SplitStack. The new tab belongs to the same worktree
// group.
func (s *Session) SplitPane(pane ID, d Direction, ratio float64) (ID, error) {
	_, t, err := s.FindPane(pane)
	if err != nil {
		return "", err
	}
	id, err := s.SplitStack(t.Stack, d, ratio, "", t.Group)
	if err != nil {
		return "", err
	}
	_, made, err := s.FindTab(id)
	if err != nil {
		return "", err
	}
	return made.Pane.ID, nil
}

// ClosePane closes a pane with its tab.
func (s *Session) ClosePane(pane ID) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	s.emit(Event{Kind: EvPaneClosed, Space: sp.ID, Tab: t.ID, Pane: pane})
	return s.CloseTab(t.ID)
}

// SwapPanes exchanges the places of the stacks two panes are in.
func (s *Session) SwapPanes(a, b ID) error {
	_, from, err := s.FindPane(a)
	if err != nil {
		return err
	}
	_, to, err := s.FindPane(b)
	if err != nil {
		return err
	}
	if from.Stack == to.Stack && a != b {
		return fmt.Errorf("%w: %q and %q are tabs of the same stack, 'qcrew tab move' changes their order", ErrInvalid, a, b)
	}
	return s.SwapStacks(from.Stack, to.Stack)
}

// SetBorder is SetStackBorder for the stack a pane is in.
func (s *Session) SetBorder(pane ID, d Direction, ratio float64) error {
	_, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	return s.SetStackBorder(t.Stack, d, ratio)
}

// EvenRow is EvenStacks for the stack a pane is in.
func (s *Session) EvenRow(pane ID, d Direction) error {
	_, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	return s.EvenStacks(t.Stack, d)
}

// ToggleZoom is SetZoom, on unless a client sees the pane alone already. Without
// that client the zoom of the space decides.
func (s *Session) ToggleZoom(id ClientID, pane ID) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	c := s.clients[id]
	return s.SetZoom(id, pane, !sp.Zoomed || c != nil && c.active[c.stack[sp.ID]] != t.ID)
}

// SetZoom is ZoomStacks for the space of a pane. With on the client has the pane
// in sight there, the others keep the tab they have.
func (s *Session) SetZoom(id ClientID, pane ID, on bool) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	c := s.clients[id]
	if on && c != nil && !sp.Root.leaf() && c.active[c.stack[sp.ID]] != t.ID {
		c.stack[sp.ID], c.active[t.Stack] = t.Stack, t.ID
		s.normalize()
		if c.space == sp.ID && !c.behind {
			s.emitView(c, EvClientView)
		}
	}
	return s.ZoomStacks(sp.ID, on)
}

// RenamePane sets the name of a pane. It may be empty.
func (s *Session) RenamePane(pane ID, name string) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	t.Pane.Name = name
	s.emit(Event{Kind: EvPaneRenamed, Space: sp.ID, Tab: t.ID, Pane: pane})
	return nil
}

// NotePane reports a change of a pane that the model does not hold itself:
// EvPaneUpdated for its title, directory or status, EvPaneExited with the exit
// status of its program, EvPaneCleared.
func (s *Session) NotePane(pane ID, kind string, code int) error {
	if kind != EvPaneUpdated && kind != EvPaneExited && kind != EvPaneCleared {
		return fmt.Errorf("%w: event %q", ErrInvalid, kind)
	}
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	s.emit(Event{Kind: kind, Space: sp.ID, Tab: t.ID, Pane: pane, Code: code})
	return nil
}

// NoteLeftovers reports that a pane that is closed by now has left processes
// behind.
func (s *Session) NoteLeftovers(pane ID) {
	s.emit(Event{Kind: EvLeftovers, Pane: pane})
}

// Neighbor returns the pane next to the given one in direction d, or the Key of a
// tab without a terminal: that of the tab which a client has active in the stack
// there. Without that client it is the one used last. ok is false at the edge.
func (s *Session) Neighbor(id ClientID, pane ID, d Direction) (next ID, ok bool, err error) {
	if !d.valid() {
		return "", false, invalidDirection(d)
	}
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return "", false, err
	}
	stack, ok := sp.Neighbor(t.Stack, d)
	if !ok {
		return "", false, nil
	}
	return s.activeIn(id, sp, stack).Key(), true, nil
}

func (s *Session) activeIn(id ClientID, sp *Space, stack ID) *Tab {
	c := s.clients[id]
	if c == nil {
		c = s.clients[s.lastActive]
	}
	if c != nil {
		if t := sp.tab(c.active[stack]); t != nil {
			return t
		}
	}
	for _, key := range s.Recent {
		if _, t, err := s.FindKey(key); err == nil && t.Stack == stack {
			return t
		}
	}
	return sp.StackTabs(stack)[0]
}

// Edges reports on which sides the stack of a pane reaches the edge of the space,
// ignoring zoom.
func (s *Session) Edges(pane ID) (left, right, up, down bool, err error) {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return false, false, false, false, err
	}
	for _, tile := range sp.Root.tiles(sp.full(), nil) {
		if r := tile.Rect; tile.Stack == t.Stack {
			left, up = r.X == 0, r.Y == 0
			right, down = r.X+r.W >= sp.Cols, r.Y+r.H >= sp.Rows
		}
	}
	return left, right, up, down, nil
}

func invalidDirection(d Direction) error { return fmt.Errorf("%w: direction %d", ErrInvalid, d) }

func noBorder(stack ID) error {
	return fmt.Errorf("%w: stack %q has no border there", ErrInvalid, stack)
}
