package client

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// OpensTabs reports whether the server has tabs without a terminal. An older one
// has none in its state either.
func (c *Client) OpensTabs() bool { return c.Can(proto.CapTabKinds) }

// ErrNoMirrors means that the server is too old to show a terminal in another space, or
// its folder there.
var ErrNoMirrors = errors.New("the server is an older version of qcrew, which cannot show a terminal in another space")

// Mirrors reports whether tabs can show terminals of other spaces, and their folders.
func (c *Client) Mirrors() bool { return c.Can(proto.CapTabMirrors) }

// Diffs reports whether tabs can show diffs.
func (c *Client) Diffs() bool { return c.Can(proto.CapTabDiffs) }

// Blames reports whether the server tells who changed the lines of a file.
func (c *Client) Blames() bool { return c.Can(proto.CapGitBlame) }

// Home returns the tab of a pane and its space, nil if there is none. For the pane of a
// mirror they are not those in view.
func (c *Client) Home(pane state.ID) (*state.Space, *state.Tab) {
	sp, t, _ := c.session.FindPane(pane)
	return sp, t
}

// TabName is the name of a tab, for a mirror that of the space its pane is in.
func (c *Client) TabName(sp *state.Space, t *state.Tab) string { return c.session.TabName(sp, t) }

// OpenTab shows the tab with the overview, files or git of a space or worktree
// group, or with a file or a terminal of another space, a new one unless it is open already.
// A later Sync calls done, or done gets ErrNoMirrors at once. What Ordered holds back waits
// until the state shows it.
func (c *Client) OpenTab(p api.TabOpen, done func(api.TabOpened, error)) {
	if (p.Kind == state.KindMirror || p.Of != "") && !c.Mirrors() {
		done(api.TabOpened{}, ErrNoMirrors)
		return
	}
	p.Focus = true
	c.ActFor(api.MethodTabOpen, p, func(res json.RawMessage, err error) {
		var out api.TabOpened
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	})
}
