package client

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// ErrNoBackground means that the server is too old to keep a client in the
// background.
var ErrNoBackground = errors.New("the server knows no clients in the background")

// AttachBackground is Attach for a client that starts in the background, see
// SetBackground. It creates no space. After ErrNoBackground conn is as before,
// and Attach still works.
func AttachBackground(conn *proto.Conn, size api.Size, env ...api.ClientEnv) (*Client, error) {
	if !conn.Agreed().Has(proto.CapBackground) {
		return nil, ErrNoBackground
	}
	return start(conn, api.ClientAttach{Size: size, Background: true}, env)
}

// SetBackground puts the client into the background, where it goes on to follow
// spaces, agents and repositories, but has no screens, no images and no view, and
// changes no size. What Ordered holds back is dropped then: it was meant for what
// the user no longer sees. Back in the foreground it is where it was, screens and
// images come anew, and Ordered waits for that. done gets ErrNoBackground from an
// older server, and is called by a later Sync otherwise.
func (c *Client) SetBackground(background bool, done func(error)) {
	if !c.conn.Agreed().Has(proto.CapBackground) {
		done(ErrNoBackground)
		return
	}
	ask := c.Ask
	if background {
		ask, c.held = c.Call, nil
	}
	ask(api.MethodClientBackground, api.ClientBackground{Background: background}, func(res json.RawMessage, err error) {
		if err == nil {
			if background { // the server forgets them at the same point
				c.screens, c.images = map[state.ID]*screen{}, proto.ImageStore{}
				c.notices = nil // it does not wait for an answer any more
			}
			err = c.setState(res)
		}
		done(err)
	})
}
