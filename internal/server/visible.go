package server

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// visible lists the panes a client sees: those of the tabs of Session.ShownTabs that
// have one. The caller holds s.mu.
func (s *Server) visible(c *client) []state.ID {
	if !c.inFront() {
		return nil
	}
	var ids []state.ID
	for _, tab := range s.shownTabs(c.id) {
		if _, t, err := s.session.FindTab(tab); err == nil && t.Kind == state.KindTerminal {
			ids = append(ids, t.Pane.ID)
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

// wireView is v, the view of c, for c. The caller holds s.mu.
func (s *Server) wireView(c *client, v state.ClientView) *api.View {
	active, _ := s.session.ActiveTabs(v.ID)
	out := &api.View{Client: v.ID, Space: v.Space, Stack: v.Stack, Tab: v.Tab, Pane: c.wirePane(v.Tab, v.Pane),
		Shown: s.shownTabs(v.ID), Active: active}
	if out.Pane == "" {
		out.Terminal = s.session.LastPane(v.ID, v.Space)
	}
	return out
}

// wirePane is the pane of a tab in a view as c takes it.
func (c *client) wirePane(tab, pane state.ID) state.ID {
	if pane == "" && c.needsPanes() {
		return tab
	}
	return pane
}

// movedView is the view of c as it is now if e says that c looks at something
// else, nil otherwise. The caller holds s.mu.
func (s *Server) movedView(c *client, e state.Event) *api.View {
	if !movesView(e) || e.Client != c.id || !c.inFront() {
		return nil
	}
	v, err := s.session.View(c.id)
	if err != nil {
		return nil
	}
	return s.wireView(c, v)
}
