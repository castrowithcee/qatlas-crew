package clienttest

import (
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// SplitTab puts a new pane beside or below the last one of a tab, as a server
// before stacks does. Everything a new server does leaves one pane in a tab.
func SplitTab(s *state.Session, pane state.ID, axis state.Axis) state.ID {
	_, t, err := s.FindPane(pane)
	if err != nil {
		panic(err)
	}
	leaf := t.Root
	for leaf.Pane == nil {
		leaf = leaf.Second
	}
	if leaf.Pane.ID != pane {
		panic("clienttest: only the last pane of a tab is split")
	}
	s.NextID++
	id := state.ID("pn_" + strconv.FormatUint(s.NextID, 36))
	*leaf = state.Node{Axis: axis, Ratio: 0.5, First: &state.Node{Pane: leaf.Pane}, Second: &state.Node{Pane: &state.Pane{ID: id}}}
	s.Reframe()
	return id
}

// ClosePane takes a pane out of a tab that SplitTab has split. Any other one closes
// with its tab.
func ClosePane(s *state.Session, pane state.ID) error {
	_, t, err := s.FindPane(pane)
	if err != nil || t.Root.Pane != nil {
		return s.ClosePane(pane)
	}
	n := t.Root
	for n.Second.Pane == nil && n.First.Pane.ID != pane {
		n = n.Second
	}
	if n.First.Pane.ID == pane {
		*n = *n.Second
	} else {
		*n = *n.First
	}
	s.Reframe()
	if v, err := s.View(me); err == nil && v.Pane == pane {
		return s.FocusPane(me, t.PaneIDs()[0])
	}
	return nil
}
