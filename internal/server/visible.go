package server

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// visible lists the panes a client sees: those of the active tab of every stack
// of its space. The caller holds s.mu.
func (s *Server) visible(c *client) []state.ID {
	if !c.inFront() {
		return nil
	}
	var ids []state.ID
	for _, tab := range s.shownTabs(c.id) {
		if _, t, err := s.session.FindTab(tab); err == nil {
			for _, tile := range t.Layout() {
				ids = append(ids, tile.Pane)
			}
		}
	}
	return ids
}

// shownTabs is Session.ShownTabs, empty for a client that is not known. The
// caller holds s.mu.
func (s *Server) shownTabs(id state.ClientID) []state.ID {
	tabs, _ := s.session.ShownTabs(id)
	return tabs
}

// wireView is called with s.mu held.
func (s *Server) wireView(v state.ClientView) *api.View {
	return &api.View{Client: v.ID, Space: v.Space, Stack: v.Stack, Tab: v.Tab, Pane: v.Pane, Shown: s.shownTabs(v.ID)}
}
