package state

import (
	"encoding/json"
	"testing"
)

func focused(t *testing.T, s *Session, c ClientID, want ID) {
	t.Helper()
	v, err := s.View(c)
	mustOK(t, err)
	if v.Pane != want {
		t.Fatalf("client %s is at %s, want %s", c, v.Pane, want)
	}
}

func split1(t *testing.T, s *Session, pane ID) ID {
	t.Helper()
	p, err := s.SplitPane(pane, Right, 0)
	mustOK(t, err)
	return p
}

// place is a session with two spaces, and in the first one two tabs with three
// panes in the second tab.
func place(t *testing.T) (s *Session, first, a, b, d, other ID) {
	t.Helper()
	s = New()
	first = s.NewSpace("one", "")
	tab, err := s.NewTab(first, "", "")
	mustOK(t, err)
	_, tb, err := s.FindTab(tab)
	mustOK(t, err)
	a = tb.PaneIDs()[0]
	b = split1(t, s, a)
	d = split1(t, s, b)
	second, err := s.FindSpace(s.NewSpace("two", ""))
	mustOK(t, err)
	return s, first, a, b, d, second.Tabs[0].PaneIDs()[0]
}

func TestNewClientTakesThePlaceOfTheLastActiveOne(t *testing.T) {
	s, first, a, b, _, other := place(t)
	mustOK(t, s.Attach("x", 80, 24))
	mustOK(t, s.FocusPane("x", b))
	mustOK(t, s.Attach("y", 80, 24))
	focused(t, s, "y", b)
	mustOK(t, s.FocusPane("y", other))
	focused(t, s, "x", b) // each keeps its own place
	mustOK(t, s.Touch("x"))
	mustOK(t, s.Attach("z", 80, 24))
	focused(t, s, "z", b)
	mustOK(t, s.SelectSpace("z", s.Spaces[1].ID))
	focused(t, s, "z", other)
	mustOK(t, s.SelectSpace("z", first))
	focused(t, s, "z", b)

	// Once saved and loaded, with no client left.
	mustOK(t, s.FocusPane("z", a))
	data, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	var v Saved
	mustOK(t, json.Unmarshal(data, &v))
	mustOK(t, v.Check())
	mustOK(t, v.Session.Attach("n", 80, 24))
	focused(t, v.Session, "n", a)
}

func TestStalePlaceFallsBack(t *testing.T) {
	s, _, _, _, _, _ := place(t)
	s.Recent = []ID{"pn_999", "tb_1", ""}
	data, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	var v Saved
	mustOK(t, json.Unmarshal(data, &v))
	mustOK(t, v.Check())
	mustOK(t, v.Session.Attach("n", 80, 24))
	focused(t, v.Session, "n", v.Session.Spaces[0].Tabs[0].PaneIDs()[0])
}

func TestClosingReturnsToThePaneUsedBefore(t *testing.T) {
	s, _, a, b, d, _ := place(t)
	mustOK(t, s.Attach("x", 80, 24))
	for _, p := range []ID{a, b, d} {
		mustOK(t, s.FocusPane("x", p))
	}
	mustOK(t, s.FocusPane("x", a))
	mustOK(t, s.ClosePane(a))
	focused(t, s, "x", d)
	mustOK(t, s.ClosePane(d))
	focused(t, s, "x", b)
}

func TestClosingASpaceGoesToTheTabUsedInTheNeighbour(t *testing.T) {
	s, _, _, b, _, other := place(t)
	mustOK(t, s.Attach("x", 80, 24))
	mustOK(t, s.FocusPane("x", b))
	mustOK(t, s.FocusPane("x", other))
	mustOK(t, s.CloseSpace(s.Spaces[1].ID))
	focused(t, s, "x", b)
}

func TestResumeOnAZoomedPane(t *testing.T) {
	s, _, a, b, _, _ := place(t)
	mustOK(t, s.Attach("x", 80, 24))
	mustOK(t, s.FocusPane("x", a))
	mustOK(t, s.ToggleZoom(b))
	mustOK(t, s.Attach("y", 80, 24))
	focused(t, s, "y", b)
}

func TestLastPaneAndSpace(t *testing.T) {
	s := New()
	if s.LastSpace("") != "" {
		t.Error("a space without spaces")
	}
	one, two := s.NewSpace("one", ""), s.NewSpace("two", "")
	first := s.Spaces[0].Tabs[0].PaneIDs()[0]
	mustOK(t, s.Attach("c", 80, 24))
	other, err := s.SplitPane(first, Right, 0)
	mustOK(t, err)
	mustOK(t, s.FocusPane("c", other))
	mustOK(t, s.SelectSpace("c", two))
	for _, id := range []ClientID{"c", ""} { // without the client the recent panes count
		if got := s.LastPane(id, one); got != other {
			t.Errorf("client %q: pane %s, want %s", id, got, other)
		}
		if got := s.LastSpace(id); got != two {
			t.Errorf("client %q: space %s, want %s", id, got, two)
		}
	}
	if s.LastPane("c", "missing") != "" {
		t.Error("a pane of a missing space")
	}
}
