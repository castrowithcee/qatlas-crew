package state

import (
	"errors"
	"testing"
)

func TestAdoptPane(t *testing.T) {
	s := New()
	s.NewSpace("work", "")
	for _, id := range []ID{"pn_zz", "pn_z1"} {
		if err := s.AdoptPane(id, "found"); err != nil {
			t.Fatal(err)
		}
		if sp, _, err := s.FindPane(id); err != nil || sp.Name != "found" {
			t.Errorf("%s is in %v, %v", id, sp, err)
		}
	}
	if len(s.Spaces) != 2 {
		t.Errorf("%d spaces", len(s.Spaces))
	}
	for range 3 {
		s.NewSpace("", "")
	}
	saved := Capture(s, nil)
	if err := saved.Check(); err != nil { // also finds an ID given twice
		t.Error(err)
	}
	for _, id := range []ID{"pn_zz", "sp_1x", "pn_", "x"} {
		if err := s.AdoptPane(id, "found"); !errors.Is(err, ErrInvalid) {
			t.Errorf("adopting %s: %v", id, err)
		}
	}
}
