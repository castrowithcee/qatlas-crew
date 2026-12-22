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
	if a := c.s.active; a != nil && a.attached {
		return a.id, nil
	}
	var last state.ClientID
	for o := range c.s.clients {
		if o.attached && (len(o.id) > len(last) || len(o.id) == len(last) && o.id > last) {
			last = o.id // the newest, if the last to act is gone
		}
	}
	if last == "" {
		return "", fmt.Errorf("%w: no client is attached to the session, so there is no view to change", errNotAttached)
	}
	return last, nil
}
