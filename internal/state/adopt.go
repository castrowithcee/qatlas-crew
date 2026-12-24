package state

import (
	"fmt"
	"strings"
)

// AdoptPane adds a pane that an earlier session had but this one does not know
// of, under its old ID. It gets a tab of its own in the last space called
// name, which is created if there is none.
func (s *Session) AdoptPane(id ID, name string) error {
	n, err := idNumber(id)
	if err != nil || !strings.HasPrefix(string(id), prefixPane+"_") {
		return fmt.Errorf("%w: pane %q", ErrInvalid, id)
	}
	if _, _, err := s.FindPane(id); err == nil {
		return fmt.Errorf("%w: pane %q exists", ErrInvalid, id)
	}
	s.NextID = max(s.NextID, n) // IDs made from now on must not repeat it
	var sp *Space
	for _, have := range s.Spaces {
		if have.Name == name && !have.AutoName {
			sp = have
		}
	}
	if sp == nil {
		sp = &Space{ID: s.newID(prefixSpace), Name: name}
		s.Spaces = append(s.Spaces, sp)
		s.emit(Event{Kind: EvSpaceCreated, Space: sp.ID})
	}
	s.addTabWith(sp, "", "", id)
	s.normalize()
	return nil
}
