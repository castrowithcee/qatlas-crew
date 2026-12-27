package server

import (
	"math"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodPaneRatio] = handle((*client).paneRatio)
	methods[api.MethodPaneEven] = handle((*client).paneEven)
	methods[api.MethodPaneZoom] = handle((*client).paneZoom)
	methods[api.MethodPaneSwap] = handle((*client).paneSwap)
	methods[api.MethodPaneMove] = handle((*client).paneMove)
	methods[api.MethodPaneFocusLast] = handle((*client).focusLast)
	methods[api.MethodPaneRename] = renaming((*state.Session).RenamePane)
	methods[api.MethodPaneFocusDirection] = handle((*client).focusDirection)
	methods[api.MethodTabRename] = renaming((*state.Session).RenameTab)
	methods[api.MethodSpaceRename] = handle((*client).spaceRename)
	methods[api.MethodTabMove] = handle((*client).tabMove)
	methods[api.MethodSpaceMove] = handle((*client).spaceMove)
}

// change is a method that only changes the session.
func (c *client) change(fn func(*state.Session) error) (any, error) {
	return nil, c.s.update(launch{}, func() error { return fn(c.s.session) })
}

func renaming(fn func(*state.Session, state.ID, string) error) handler {
	return handle(func(c *client, p api.Rename) (any, error) {
		if err := checkName(p.Name); err != nil {
			return nil, err
		}
		return c.change(func(s *state.Session) error { return fn(s, p.ID, p.Name) })
	})
}

// spaceRename with an empty name goes back to the name of the folder.
func (c *client) spaceRename(p api.Rename) (any, error) {
	if err := checkName(p.Name); err != nil {
		return nil, err
	}
	_, err := c.change(func(s *state.Session) error { return s.RenameSpace(p.ID, p.Name) })
	if err == nil {
		c.s.nameNow(p.ID)
	}
	return nil, err
}

func direction(name string) (state.Direction, error) {
	d, ok := directions[name]
	if !ok {
		return 0, invalid("unknown direction")
	}
	return d, nil
}

func (c *client) paneRatio(p api.PaneRatio) (any, error) {
	d, err := direction(p.Side)
	if err != nil {
		return nil, err
	}
	if math.IsNaN(p.Ratio) || p.Ratio < 0 || p.Ratio > 1 {
		return nil, invalid("ratio %g", p.Ratio)
	}
	return c.change(func(s *state.Session) error { return s.SetBorder(p.Pane, d, p.Ratio) })
}

func (c *client) paneEven(p api.PaneEven) (any, error) {
	var d state.Direction
	if p.Side != "" {
		var err error
		if d, err = direction(p.Side); err != nil {
			return nil, err
		}
	}
	return c.change(func(s *state.Session) error { return s.EvenRow(p.Pane, d) })
}

func (c *client) paneZoom(p api.PaneZoom) (any, error) {
	return c.change(func(s *state.Session) error {
		viewer, _ := c.viewer() // "" without one
		switch p.Mode {
		case "", api.ZoomToggle:
			return s.ToggleZoom(viewer, p.ID)
		case api.ZoomOn, api.ZoomOff:
			return s.SetZoom(viewer, p.ID, p.Mode == api.ZoomOn)
		}
		return invalid("unknown mode")
	})
}

func (c *client) paneSwap(p api.PaneSwap) (any, error) {
	if (p.With == "") == (p.Direction == "") {
		return nil, invalid("either a pane or a direction to swap with")
	}
	var d state.Direction
	if p.Direction != "" {
		var err error
		if d, err = direction(p.Direction); err != nil {
			return nil, err
		}
	}
	return c.change(func(s *state.Session) error {
		if p.With == "" {
			sp, t, err := s.FindPane(p.Pane)
			if err != nil {
				return err
			}
			if stack, ok := sp.Neighbor(t.Stack, d); ok {
				return s.SwapStacks(t.Stack, stack)
			}
			return nil
		}
		return s.SwapPanes(p.Pane, p.With)
	})
}

func (c *client) paneMove(p api.PaneMove) (any, error) {
	m := state.Move{Tab: p.Tab, Space: p.Space, NewSpace: p.NewSpace, Target: p.Target, Ratio: p.Ratio,
		Name: p.Name, TabName: p.TabName}
	if p.Direction != "" {
		var err error
		if m.Side, err = direction(p.Direction); err != nil {
			return nil, err
		}
	}
	if math.IsNaN(p.Ratio) || p.Ratio < 0 || p.Ratio > 1 {
		return nil, invalid("ratio %g", p.Ratio)
	}
	if err := checkName(p.Name); err != nil {
		return nil, err
	}
	if err := checkName(p.TabName); err != nil {
		return nil, err
	}
	var out api.Created
	_, err := c.change(func(s *state.Session) error {
		if p.Focus {
			viewer, err := c.viewer()
			if err != nil {
				return err
			}
			m.Client = viewer
		}
		if err := s.MovePane(p.Pane, m); err != nil {
			return err
		}
		sp, t, err := s.FindPane(p.Pane)
		if err != nil {
			return err
		}
		out = api.Created{Space: sp.ID, Tab: t.ID, Pane: p.Pane}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if p.NewSpace {
		c.s.nameNow(out.Space)
	}
	return out, nil
}

func (c *client) focusLast(none) (any, error) {
	return c.change(func(s *state.Session) error {
		viewer, err := c.viewer()
		if err != nil {
			return err
		}
		return s.FocusLast(viewer)
	})
}

func (c *client) focusDirection(p api.PaneDirection) (any, error) {
	d, err := direction(p.Direction)
	if err != nil {
		return nil, err
	}
	out := api.Target{ID: p.Pane}
	_, err = c.change(func(s *state.Session) error {
		viewer, err := c.viewer()
		if err != nil {
			return err
		}
		id, ok, err := s.Neighbor(viewer, p.Pane, d)
		if err != nil || !ok {
			return err
		}
		out.ID = id
		return s.FocusPane(viewer, id)
	})
	return out, err
}

func (c *client) tabMove(p api.TabMove) (any, error) {
	return c.change(func(s *state.Session) error { return s.MoveTab(p.ID, p.Space, p.Index) })
}

func (c *client) spaceMove(p api.SpaceMove) (any, error) {
	return c.change(func(s *state.Session) error { return s.MoveSpace(p.ID, p.Index) })
}
