// What a client in the background is kept out of follows herdr
// (src/server/headless/surface_interest.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var errBackground = errors.New("the client is in the background")

func init() { methods[api.MethodClientBackground] = handle((*client).setBackground) }

// inFront reports whether the client takes part in the session: it sees panes,
// has a say in their size, focus and colors, and is the one programs turn to.
// One in the background only hears about changes. The caller holds Server.mu.
func (c *client) inFront() bool { return c.attached && !c.background }

func (c *client) setBackground(p api.ClientBackground) (any, error) {
	return c.switchTo(p.Background, func() error {
		if !c.attached {
			return errNotAttached
		}
		return nil
	})
}

// switchTo puts the client into the background or the foreground, after prepare,
// and returns the state it has there.
func (c *client) switchTo(background bool, prepare func() error) (json.RawMessage, error) {
	if background { // what others would see of it goes, as when it leaves
		c.endCopying()
		c.endDrag("")
	}
	var res json.RawMessage
	err := c.s.update(launch{}, func() error {
		if err := prepare(); err != nil {
			return err
		}
		move := c.toFront
		if background {
			move = c.toBackground
		}
		if err := move(); err != nil {
			return err
		}
		if !c.sending { // the state has everything up to here
			c.seq = c.s.session.EventSeq
		}
		res = encode(c.s.snapshot(c))
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Outside of the lock: the one waits for what is being sent, the other
	// connects to sockets.
	if background {
		c.forgetScreens()
		c.s.ssh.behind(c.id)
	} else if c.env != nil {
		c.s.ssh.attach(c.id, *c.env)
	}
	return res, nil
}

// toBackground is called with Server.mu held.
func (c *client) toBackground() error {
	if err := c.s.session.Behind(c.id); err != nil {
		return err
	}
	c.background = true
	if c.s.active == c {
		c.s.active = nil
	}
	if a := c.asked; a != nil { // it cannot show the notification any more
		c.asked = nil
		a.answer <- api.NotifyNoClient
	}
	c.s.sync(launch{}) // no event says that a client went
	return nil
}

// toFront makes the client the one that acted last. The caller holds
// Server.mu.
func (c *client) toFront() error {
	if err := c.s.session.Front(c.id); err != nil {
		return err
	}
	c.background = false
	if !c.yields() {
		if err := c.s.session.Touch(c.id); err != nil {
			return err
		}
	}
	c.s.active = c
	c.s.look(true)
	c.s.sync(launch{}) // no event says that a client came
	poke(c.s.gitWake)
	return nil
}

// yields reports whether the space keeps its size when the client comes to it:
// nobody is at the client's terminal, and somebody at another one is at the space.
func (c *client) yields() bool {
	if !c.blurred {
		return false
	}
	space := func(id state.ClientID) state.ID {
		v, _ := c.s.session.View(id)
		return v.Space
	}
	for o := range c.s.clients {
		if o != c && o.inFront() && !o.blurred && space(o.id) == space(c.id) {
			return true
		}
	}
	return false
}

// forgetScreens starts the book anew, as the client does when it reads the
// answer. No screen or image is on its way after that.
func (c *client) forgetScreens() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	c.book = newBook()
}
