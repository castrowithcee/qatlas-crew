package state

// Edges reports on which sides a pane reaches the edge of its tab, ignoring
// zoom.
func (s *Session) Edges(pane ID) (left, right, up, down bool, err error) {
	_, t, err := s.FindPane(pane)
	if err != nil {
		return false, false, false, false, err
	}
	for _, tile := range t.Root.tiles(Rect{0, 0, t.Cols, t.Rows}, nil) {
		if r := tile.Rect; tile.Pane == pane {
			left, up = r.X == 0, r.Y == 0
			right, down = r.X+r.W >= t.Cols, r.Y+r.H >= t.Rows
		}
	}
	return left, right, up, down, nil
}

// SetZoom zooms a pane to its whole tab, or with on unset ends the zoom of
// that tab. It changes nothing if things are so already.
func (s *Session) SetZoom(pane ID, on bool) error {
	_, t, err := s.FindPane(pane)
	switch {
	case err != nil:
		return err
	case on && t.Zoomed != pane:
		return s.ToggleZoom(pane)
	case !on && t.Zoomed != "":
		return s.ToggleZoom(t.Zoomed)
	}
	return nil
}
