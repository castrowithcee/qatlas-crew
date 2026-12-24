package state

import (
	"fmt"
	"slices"
)

// MoveSpaces puts the spaces ids, in this order, in front of before, or at the
// end without one. Pinned spaces stay among the pinned ones and the others
// below them.
func (s *Session) MoveSpaces(ids []ID, before ID) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: no spaces to move", ErrInvalid)
	}
	moved := make([]*Space, 0, len(ids))
	for _, id := range ids {
		sp, err := s.FindSpace(id)
		if err != nil {
			return err
		}
		if slices.Contains(moved, sp) {
			return fmt.Errorf("%w: space %q is named twice", ErrInvalid, id)
		}
		moved = append(moved, sp)
	}
	rest := slices.DeleteFunc(slices.Clone(s.Spaces), func(sp *Space) bool { return slices.Contains(moved, sp) })
	at := len(rest)
	if before != "" {
		sp, err := s.FindSpace(before)
		if err != nil {
			return err
		}
		if at = slices.Index(rest, sp); at < 0 {
			return fmt.Errorf("%w: space %q cannot go in front of itself", ErrInvalid, before)
		}
	}
	next := slices.Insert(rest, at, moved...)
	slices.SortStableFunc(next, func(a, b *Space) int { return b2i(b.Pinned) - b2i(a.Pinned) })
	if slices.Equal(next, s.Spaces) {
		return nil
	}
	s.Spaces = next
	for _, sp := range moved {
		s.emit(Event{Kind: EvSpaceMoved, Space: sp.ID})
	}
	return nil
}
