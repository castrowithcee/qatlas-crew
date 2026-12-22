package client

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// RunCommand asks the server to run a command. A later Sync calls done. What
// Ordered holds back waits until the state shows a new pane or popup.
func (c *Client) RunCommand(r api.CommandRun, done func(api.CommandStarted, error)) {
	c.Call(api.MethodCommandRun, r, func(res json.RawMessage, err error) {
		var out api.CommandStarted
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	})
	if r.Type != api.CommandBackground {
		c.settling = c.readState()
	}
}

// CommandsEnded returns the ends of commands since the last call, see
// api.EventCommandEnded.
func (c *Client) CommandsEnded() []api.Event {
	out := c.ended
	c.ended = nil
	return out
}
