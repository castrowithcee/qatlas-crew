package state

import (
	"errors"
	"fmt"
)

// Validate checks every rule of the model and returns all violations joined.
// A correct operation sequence never makes it fail.
func (s *Session) Validate() error {
	var errs []error
	seen := map[ID]bool{}
	use := func(id ID) {
		if id == "" || seen[id] {
			errs = append(errs, fmt.Errorf("empty or duplicate id %q", id))
		}
		seen[id] = true
	}
	use(s.ID)
	tabs := map[ID]*Tab{}
	for i, sp := range s.Spaces {
		if sp.Pinned && i > 0 && !s.Spaces[i-1].Pinned {
			errs = append(errs, fmt.Errorf("pinned space %s is below an unpinned one", sp.ID))
		}
		use(sp.ID)
		errs = append(errs, validateSpace(sp, use)...)
		for _, t := range sp.Tabs {
			tabs[t.ID] = t
		}
	}
	if len(errs) == 0 { // broken trees cannot be walked
		errs = s.validateAgentNames()
	}
	errs = append(errs, s.validateClients(tabs)...)
	errs = append(errs, s.validateLog()...)
	return errors.Join(errs...)
}

func validateSpace(sp *Space, use func(ID)) (errs []error) {
	if len(sp.Tabs) == 0 {
		errs = append(errs, fmt.Errorf("space %s has no tab", sp.ID))
	}
	groups := map[ID]bool{}
	for _, g := range sp.Groups {
		use(g.ID)
		groups[g.ID] = true
	}
	for _, t := range sp.Tabs {
		use(t.ID)
		if t.Group != "" && !groups[t.Group] {
			errs = append(errs, fmt.Errorf("tab %s has unknown group %s", t.ID, t.Group))
		}
		errs = append(errs, validateTab(t, use)...)
	}
	return errs
}

func validateTab(t *Tab, use func(ID)) (errs []error) {
	if err := checkNode(t.Root); err != nil {
		return []error{fmt.Errorf("tab %s: %w", t.ID, err)}
	}
	for _, id := range t.PaneIDs() {
		use(id)
	}
	if t.Zoomed != "" && !t.hasPane(t.Zoomed) {
		errs = append(errs, fmt.Errorf("tab %s zooms unknown pane %s", t.ID, t.Zoomed))
	}
	if t.Cols < 1 || t.Rows < 1 {
		return append(errs, fmt.Errorf("tab %s has size %dx%d", t.ID, t.Cols, t.Rows))
	}
	if err := checkCover(t.Root.tiles(Rect{0, 0, t.Cols, t.Rows}, nil), t.Cols, t.Rows); err != nil {
		errs = append(errs, fmt.Errorf("tab %s: %w", t.ID, err))
	}
	if l := t.Layout(); t.Zoomed != "" && (len(l) != 1 || l[0].Rect != Rect{0, 0, t.Cols, t.Rows}) {
		errs = append(errs, fmt.Errorf("tab %s: zoomed pane does not fill the tab", t.ID))
	}
	return errs
}

func checkNode(n *Node) error {
	switch {
	case n == nil:
		return errors.New("missing node")
	case n.leaf():
		if n.First != nil || n.Second != nil {
			return errors.New("leaf with children")
		}
		return nil
	case n.Axis != Row && n.Axis != Column:
		return errors.New("split without axis")
	case !(n.Ratio > 0 && n.Ratio < 1): // an area of a long row is below MinRatio
		return fmt.Errorf("ratio %v out of range", n.Ratio)
	}
	if err := checkNode(n.First); err != nil {
		return err
	}
	return checkNode(n.Second)
}

// checkCover requires that the tiles cover every cell of the tab exactly once.
func checkCover(tiles []Tile, cols, rows int) error {
	cells := make([]int, cols*rows)
	for _, t := range tiles {
		r := t.Rect
		if r.X < 0 || r.Y < 0 || r.W < 0 || r.H < 0 || r.X+r.W > cols || r.Y+r.H > rows {
			return fmt.Errorf("pane %s outside the tab: %+v", t.Pane, r)
		}
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				cells[y*cols+x]++
			}
		}
	}
	for i, n := range cells {
		if n != 1 {
			return fmt.Errorf("cell %d,%d covered %d times", i%cols, i/cols, n)
		}
	}
	return nil
}

func (s *Session) validateClients(tabs map[ID]*Tab) (errs []error) {
	for _, c := range s.clients {
		if t := tabs[c.tab]; t == nil && len(tabs) > 0 {
			errs = append(errs, fmt.Errorf("client %s looks at unknown tab %q", c.id, c.tab))
		}
		if len(c.focus) != len(tabs) {
			errs = append(errs, fmt.Errorf("client %s has %d focus entries for %d tabs", c.id, len(c.focus), len(tabs)))
		}
		for id, t := range tabs {
			if p, ok := c.focus[id]; !ok || !t.hasPane(p) {
				errs = append(errs, fmt.Errorf("client %s has no valid focus in tab %s", c.id, id))
			}
		}
	}
	for _, t := range tabs {
		if o := t.sizeOwner; o != "" {
			c, ok := s.clients[o]
			if !ok || c.behind || c.tab != t.ID || c.cols != t.Cols || c.rows != t.Rows {
				errs = append(errs, fmt.Errorf("tab %s has a bad size owner %s", t.ID, o))
			}
		}
	}
	return errs
}

func (s *Session) validateLog() (errs []error) {
	if uint64(len(s.log)) > s.EventSeq {
		errs = append(errs, errors.New("more events than sequence numbers"))
	}
	for i, e := range s.log {
		if want := s.EventSeq - uint64(len(s.log)) + uint64(i) + 1; e.Seq != want {
			errs = append(errs, fmt.Errorf("event %d has seq %d, want %d", i, e.Seq, want))
		}
	}
	return errs
}
