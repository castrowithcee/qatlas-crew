package state

import (
	"fmt"
	"slices"
)

// SplitPane splits a pane and returns the new pane. d says on which side the
// new pane goes. ratio is its share of the old one and counts as a dragged
// border; with 0 the row is evened out, or if it is dragged, the pane halved.
// Splitting ends zoom.
func (s *Session) SplitPane(pane ID, d Direction, ratio float64) (ID, error) {
	if !d.valid() {
		return "", invalidDirection(d)
	}
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return "", err
	}
	leaf, _ := findLeaf(t.Root, nil, pane)
	p := &Pane{ID: s.newID(prefixPane)}
	splitLeaf(leaf, p, d, ratio)
	t.Root.settle()
	t.Zoomed = ""
	s.emit(Event{Kind: EvPaneCreated, Space: sp.ID, Tab: t.ID, Pane: p.ID})
	s.emit(Event{Kind: EvLayoutChanged, Space: sp.ID, Tab: t.ID})
	s.normalize()
	return p.ID, nil
}

// ClosePane removes a pane. Its row is evened out, or if it is dragged, its
// neighbor takes the room. Closing the last pane
// of a tab closes the tab.
func (s *Session) ClosePane(pane ID) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	if t.Root.leaf() {
		return s.CloseTab(t.ID)
	}
	s.unsplit(sp, t, pane)
	s.emit(Event{Kind: EvPaneClosed, Space: sp.ID, Tab: t.ID, Pane: pane})
	s.emit(Event{Kind: EvLayoutChanged, Space: sp.ID, Tab: t.ID})
	s.normalize()
	return nil
}

// unsplit takes a pane out of a tab that has others.
func (s *Session) unsplit(sp *Space, t *Tab, pane ID) {
	leaf, parent := findLeaf(t.Root, nil, pane)
	sibling := parent.First
	if sibling == leaf {
		sibling = parent.Second
	}
	if s.uncover(t, leaf.Pane) {
		s.emit(Event{Kind: EvTabZoomed, Space: sp.ID, Tab: t.ID, Pane: t.Zoomed})
	}
	leaf.Pane.Over = nil
	s.refocus(t, pane, sibling.firstLeaf().ID)
	t.Root.giveAway(leaf, parent)
	*parent = *sibling
	t.Root.settle()
	if t.Zoomed == pane {
		t.Zoomed = ""
	}
}

// SwapPanes exchanges the places of two panes of one tab.
func (s *Session) SwapPanes(a, b ID) error {
	sp, t, err := s.FindPane(a)
	if err != nil {
		return err
	}
	if !t.hasPane(b) {
		return fmt.Errorf("%w: pane %q is not in the tab of %q", ErrInvalid, b, a)
	}
	la, _ := findLeaf(t.Root, nil, a)
	lb, _ := findLeaf(t.Root, nil, b)
	la.Pane, lb.Pane = lb.Pane, la.Pane
	s.emit(Event{Kind: EvLayoutChanged, Space: sp.ID, Tab: t.ID})
	return nil
}

// SetRatio sets the share of pane in the split it belongs to, which then
// counts as dragged. A ratio outside of 0 to 1 is clamped to
// MinRatio..MaxRatio.
func (s *Session) SetRatio(pane ID, ratio float64) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	leaf, parent := findLeaf(t.Root, nil, pane)
	if parent == nil {
		return fmt.Errorf("%w: pane %q is not split", ErrInvalid, pane)
	}
	if !(ratio > 0 && ratio < 1) {
		ratio = clampRatio(ratio)
	}
	if parent.First == leaf {
		parent.Ratio = ratio
	} else {
		parent.Ratio = 1 - ratio
	}
	parent.Dragged = true
	t.Root.settle()
	s.emit(Event{Kind: EvLayoutChanged, Space: sp.ID, Tab: t.ID})
	return nil
}

// SetBorder moves the border on side d of a pane to ratio of the room of the
// nearest split that has that border. Only the two areas of the row at the
// border change, and the row counts as dragged.
func (s *Session) SetBorder(pane ID, d Direction, ratio float64) error {
	if !d.valid() {
		return invalidDirection(d)
	}
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	split := t.Root.splitOf(pane, d)
	if split == nil {
		return noBorder(pane)
	}
	t.Root.move(Rect{0, 0, t.Cols, t.Rows}, split, ratio)
	s.emit(Event{Kind: EvLayoutChanged, Space: sp.ID, Tab: t.ID})
	return nil
}

func invalidDirection(d Direction) error { return fmt.Errorf("%w: direction %d", ErrInvalid, d) }

func noBorder(pane ID) error {
	return fmt.Errorf("%w: pane %q has no border there", ErrInvalid, pane)
}

// ToggleZoom zooms a pane to the whole tab, or ends the zoom if it is the
// zoomed one.
func (s *Session) ToggleZoom(pane ID) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	if t.Zoomed == pane {
		t.Zoomed = ""
	} else {
		t.Zoomed = pane
	}
	s.emit(Event{Kind: EvTabZoomed, Space: sp.ID, Tab: t.ID, Pane: t.Zoomed})
	return nil
}

// RenamePane sets the name of a pane. It may be empty.
func (s *Session) RenamePane(pane ID, name string) error {
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	leaf, _ := findLeaf(t.Root, nil, pane)
	leaf.Pane.Name = name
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

// Neighbor returns the pane next to the given one in direction d, ignoring
// zoom. ok is false at the edge.
func (s *Session) Neighbor(pane ID, d Direction) (id ID, ok bool, err error) {
	if !d.valid() {
		return "", false, fmt.Errorf("%w: direction %d", ErrInvalid, d)
	}
	_, t, err := s.FindPane(pane)
	if err != nil {
		return "", false, err
	}
	id, ok = neighbor(t.Root.tiles(Rect{0, 0, t.Cols, t.Rows}, nil), pane, d)
	return id, ok, nil
}

// redirect points every client that looks at tab gone at tab to.
func (s *Session) redirect(gone, to ID) {
	for _, c := range s.clients {
		if c.tab == gone {
			c.tab = to
		}
	}
}

// refocus moves the focus of clients away from a pane of a tab: back to the
// pane of that tab used before it, to other if there is none.
func (s *Session) refocus(t *Tab, from, other ID) {
	for _, c := range s.clients {
		if c.focus[t.ID] != from {
			continue
		}
		c.focus[t.ID] = other
		if i := slices.IndexFunc(c.recent, func(p ID) bool { return p != from && t.hasPane(p) }); i >= 0 {
			c.focus[t.ID] = c.recent[i]
		}
	}
}
