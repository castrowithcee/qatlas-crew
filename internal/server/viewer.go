package server

import (
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// viewer returns the client whose view a request changes: the caller, or for
// one without a view the attached client that acted last. The caller holds
// Server.mu.
func (c *client) viewer() (state.ClientID, error) {
	if c.attached {
		return c.id, nil
	}
	if f := c.s.foreground(); f != nil {
		return f.id, nil
	}
	return "", fmt.Errorf("%w: no client is attached to the session, so there is no view to change", errNotAttached)
}

// foreground returns the attached client that acted last, the newest if that
// one is gone, nil without any. The caller holds s.mu.
func (s *Server) foreground() *client {
	if a := s.active; a != nil && a.attached {
		return a
	}
	var last *client
	for o := range s.clients {
		if o.attached && (last == nil || len(o.id) > len(last.id) || len(o.id) == len(last.id) && o.id > last.id) {
			last = o
		}
	}
	return last
}
