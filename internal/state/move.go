// The destinations of a move follow herdr (src/app/api/panes.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package state

import (
	"fmt"
	"slices"
)

// Move says where MovePane takes a pane, always with its tab: into the stack of
// Tab right behind it, or with Side or Ratio into a new stack beside that one,
// among the tabs of Space, or with NewSpace to a new space. Exactly one of the
// three is set.
type Move struct {
	Tab, Space ID
	NewSpace   bool
	Target     ID        // the pane of Tab, "" for whichever it is
	Side       Direction // of the stack of Tab, 0 with a Ratio means Right
	Ratio      float64   // share of the new stack, 0 as in SplitStack
	Name       string    // of the tab in Space, or of the new space. "" keeps the one of the tab
	TabName    string    // of the tab in the new space, "" to keep it
	Client     ClientID  // whose focus follows the pane, "" for none
}

// MovePane takes a pane with its tab to another place. Both keep their IDs. A
// stack or space left empty is removed. A move that is refused changes nothing.
func (s *Session) MovePane(pane ID, m Move) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	if err := s.checkMove(t, m); err != nil {
		return err
	}
	name := m.Name
	switch {
	case m.Tab != "":
		s.moveToTab(sp, t, m)
	case m.NewSpace:
		at := s.putSpace(m.Name, m.Name == "", sp.Host)
		// The size of the space it leaves, so that the program is not resized twice.
		at.Cols, at.Rows, at.cell, at.OneTab = sp.Cols, sp.Rows, sp.cell, sp.OneTab
		s.moveTab(sp, at, t, at.Root.Stack, 0)
		name = m.TabName
	default:
		at, _ := s.FindSpace(m.Space)
		s.moveTab(sp, at, t, s.stackAmong(sp, at, t), len(at.Tabs))
	}
	if name != "" {
		_ = s.RenameTab(t.ID, name)
	}
	sp, _, _ = s.FindTab(t.ID)
	s.emit(Event{Kind: EvPaneMoved, Space: sp.ID, Tab: t.ID, Pane: pane, Stack: t.Stack})
	if m.Client != "" {
		return s.FocusPane(m.Client, pane)
	}
	return nil
}

func (s *Session) moveToTab(sp *Space, t *Tab, m Move) {
	at, to, _ := s.FindTab(m.Tab)
	if m.Side == 0 && m.Ratio == 0 {
		others := slices.DeleteFunc(at.StackTabs(to.Stack), func(o *Tab) bool { return o == t })
		index := slices.Index(others, to) + 1
		if i := slices.Index(others, at.ShowingPane(t.Pane.ID)); i >= 0 && i < index {
			index-- // its mirror goes
		}
		s.moveTabTo(sp, at, t, to.Stack, index)
		return
	}
	side := m.Side
	if side == 0 {
		side = Right
	}
	s.moveTab(sp, at, t, s.putStack(at, to.Stack, side, m.Ratio), len(at.Tabs))
	s.stacksChanged(at)
}

// stackAmong is the stack a tab goes to among the tabs of space at: that of a new
// tab there. In its own space it stays where it is, unless it has a stack for
// itself.
func (s *Session) stackAmong(sp, at *Space, t *Tab) ID {
	if at != sp {
		return s.stackFor(at)
	}
	leaf, parent := findLeaf(sp.Root, nil, t.Stack)
	if parent == nil || len(sp.StackTabs(t.Stack)) > 1 {
		return t.Stack
	}
	if active := s.stackFor(sp); active != t.Stack {
		return active
	}
	return parent.other(leaf).firstLeaf()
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
		return fmt.Errorf("%w: a pane moves to a tab, a space or a new space", ErrInvalid)
	case m.Tab == "" && (m.Target != "" || m.Side != 0 || m.Ratio != 0):
		return fmt.Errorf("%w: only a move to a tab has a pane, side and ratio", ErrInvalid)
	case m.Tab != "" && m.Name != "" || !m.NewSpace && m.TabName != "":
		return fmt.Errorf("%w: only a move to a space takes a name", ErrInvalid)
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
	case m.Target != "" && m.Target != to.Key():
		return fmt.Errorf("%w: pane %q is not in tab %q", ErrNotFound, m.Target, m.Tab)
	case m.Side != 0 && !m.Side.valid():
		return invalidDirection(m.Side)
	}
	return nil
}
