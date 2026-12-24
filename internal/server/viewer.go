package server

import (
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// viewer returns the client whose view a request changes: the caller, or for
// one without a view the client in the foreground. One in the background may
// change neither. The caller holds Server.mu.
func (c *client) viewer() (state.ClientID, error) {
	switch {
	case c.background:
		return "", errBackground
	case c.attached:
		return c.id, nil
	}
	if f := c.s.foreground(); f != nil {
		return f.id, nil
	}
	return "", fmt.Errorf("%w: no client is attached in the foreground, so there is no view to change", errNotAttached)
}

// foreground returns the client that acted last, the newest in the foreground
// if that one is gone, nil without any. The caller holds s.mu.
func (s *Server) foreground() *client {
	if a := s.active; a != nil && a.inFront() {
		return a
	}
	var last *client
	for o := range s.clients {
		if o.inFront() && (last == nil || len(o.id) > len(last.id) || len(o.id) == len(last.id) && o.id > last.id) {
			last = o
		}
	}
	return last
}
