package server

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// visible lists the panes a client sees: those whose terminals the tabs of
// Session.ShownTabs show, also those of another space. The caller holds s.mu.
func (s *Server) visible(c *client) []state.ID {
	if !c.inFront() {
		return nil
	}
	var ids []state.ID
	for _, tab := range s.shownTabs(c.id) {
		if _, t, err := s.session.FindTab(tab); err == nil && t.Terminal() != "" && c.shown(t) {
			ids = append(ids, t.Terminal())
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
	out := &api.View{Client: v.ID, Space: v.Space, Stack: v.Stack, Tab: v.Tab, Pane: s.wirePane(c, v.Tab, v.Pane),
		Shown: s.shownTabs(v.ID), Active: active}
	if out.Pane == "" {
		out.Terminal = s.session.LastPane(v.ID, v.Space)
	}
	return out
}

// shown reports whether c draws the terminal of a tab. An older client does not know that of a mirror.
func (c *client) shown(t *state.Tab) bool {
	return t.Kind != state.KindMirror || c.conn.Agreed().Has(proto.CapTabMirrors)
}

// wirePane is the pane of a tab in a view as c takes it. One that does not know mirrors must not take the pane of
// another tab for that of this one, for it would close it. The caller holds s.mu.
func (s *Server) wirePane(c *client, tab, pane state.ID) state.ID {
	if _, own, err := s.session.FindPane(pane); err == nil && own.ID != tab && !c.conn.Agreed().Has(proto.CapTabMirrors) {
		pane = ""
	}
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
