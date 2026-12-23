package client

import (
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Placements returns where the images of a pane are, in drawing order, nil if
// it has none. The list may be a moment ahead of or behind the screen, see its
// Revision. Its values come from programs and are untrusted. The caller must
// not change it.
func (c *Client) Placements(pane state.ID) *proto.Placements {
	return c.images.Placements(string(pane))
}

// Picture returns an image of a pane by the key of a placement. ok is false
// while its pixels are still on the way. The caller must not change them.
func (c *Client) Picture(pane state.ID, key uint64) (p proto.Picture, ok bool) {
	return c.images.Picture(string(pane), key)
}

// takeImages takes an image frame. What breaks the rules ends the connection:
// both sides must agree on what this one holds. For the same reason only the
// server says when a pane has no images any more, also when it closes. The
// state may tell that earlier, with chunks still to come.
func (c *Client) takeImages(in *proto.Incoming) {
	var err error
	if in.Image != nil {
		err = c.images.Add(in.Image)
	} else if p := in.Placements; len(p.List) == 0 && len(p.Keep) == 0 {
		c.images.Drop(p.Pane)
	} else {
		err = c.images.Place(p)
	}
	if err != nil {
		c.end(fmt.Errorf("%w (%w)", ErrClosed, err))
	}
}
