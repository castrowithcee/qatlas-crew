package server

import (
	"math"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodPaneRatio] = handle((*client).paneRatio)
	methods[api.MethodPaneZoom] = handle((*client).paneZoom)
	methods[api.MethodPaneSwap] = handle((*client).paneSwap)
	methods[api.MethodPaneRename] = renaming((*state.Session).RenamePane)
	methods[api.MethodPaneFocusDirection] = handle((*client).focusDirection)
	methods[api.MethodTabRename] = renaming((*state.Session).RenameTab)
	methods[api.MethodSpaceRename] = renaming((*state.Session).RenameSpace)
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

func (c *client) paneZoom(p api.PaneZoom) (any, error) {
	switch p.Mode {
	case "", api.ZoomToggle:
		return c.change(func(s *state.Session) error { return s.ToggleZoom(p.ID) })
	case api.ZoomOn, api.ZoomOff:
		return c.change(func(s *state.Session) error { return s.SetZoom(p.ID, p.Mode == api.ZoomOn) })
	}
	return nil, invalid("unknown mode")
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
		with := p.With
		if with == "" {
			id, ok, err := s.Neighbor(p.Pane, d)
			if err != nil || !ok {
				return err
			}
			with = id
		}
		return s.SwapPanes(p.Pane, with)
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
		id, ok, err := s.Neighbor(p.Pane, d)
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
