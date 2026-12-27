package client

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// OpensTabs reports whether the server has tabs without a terminal. An older one
// has none in its state either.
func (c *Client) OpensTabs() bool { return c.Can(proto.CapTabKinds) }

// OpenTab shows the tab with the overview, files or git of a space or worktree
// group, or with a file, a new one unless it is open already. A later Sync calls done. What
// Ordered holds back waits until the state shows it.
func (c *Client) OpenTab(p api.TabOpen, done func(api.TabOpened, error)) {
	p.Focus = true
	c.ActFor(api.MethodTabOpen, p, func(res json.RawMessage, err error) {
		var out api.TabOpened
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	})
}
