package state

import (
	"slices"
	"testing"
)

func TestMoveSpaces(t *testing.T) {
	s := New()
	a, b, c, d := s.NewSpace("a", ""), s.NewSpace("b", ""), s.NewSpace("c", ""), s.NewSpace("d", "")
	mustOK(t, s.PinSpace(a, true))
	mustOK(t, s.PinSpace(b, true))
	order := func() (ids []ID) {
		for _, sp := range s.Spaces {
			ids = append(ids, sp.ID)
		}
		return ids
	}
	// Pinned spaces stay above, whatever they are put in front of.
	mustOK(t, s.MoveSpaces([]ID{d, b}, a))
	if got := order(); !slices.Equal(got, []ID{b, a, d, c}) {
		t.Errorf("order %v", got)
	}
	mustOK(t, s.MoveSpaces([]ID{d, b}, ""))
	if got := order(); !slices.Equal(got, []ID{a, b, c, d}) {
		t.Errorf("order at the end %v", got)
	}
	seq := s.EventSeq
	mustOK(t, s.MoveSpaces([]ID{c, d}, ""))
	if s.EventSeq != seq {
		t.Error("an unchanged order made an event")
	}
	for name, err := range map[string]error{
		"none":          s.MoveSpaces(nil, ""),
		"twice":         s.MoveSpaces([]ID{c, c}, ""),
		"unknown":       s.MoveSpaces([]ID{"sp_99"}, ""),
		"before itself": s.MoveSpaces([]ID{c}, c),
	} {
		if err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	valid(t, s)
}
