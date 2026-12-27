package server

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodPaneInputSet] = handle((*client).paneInputSet)
	methods[api.MethodSpaceMoveBlock] = handle((*client).spaceMoveBlock)
	methods[api.MethodPaneClearAgentAuthority] = handle((*client).paneClearAgentAuthority)
	methods[api.MethodPaneReleaseAgent] = handle((*client).paneReleaseAgent)
}

func (c *client) spaceMoveBlock(p api.SpaceMoveBlock) (any, error) {
	return c.change(func(s *state.Session) error { return s.MoveSpaces(p.Spaces, p.Before) })
}

func (c *client) paneInputSet(p api.PaneInputSet) (any, error) {
	if p.RightClick != api.RightClickMenu && p.RightClick != api.RightClickPane {
		return nil, invalid("the right button goes to menu or pane")
	}
	return nil, c.s.update(launch{}, func() error {
		target := c.s.panes[p.Pane]
		if target == nil {
			return c.s.noPane(p.Pane)
		}
		target.passRight = p.RightClick == api.RightClickPane
		return c.s.session.NotePane(p.Pane, state.EvPaneUpdated, 0)
	})
}
