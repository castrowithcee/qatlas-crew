package client

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// Request sends a request and waits for its answer. It is for other goroutines than the one that calls Sync, which has
// to go on doing that. ErrClosed means that the connection is gone and that nobody knows what became of the request.
func (c *Client) Request(method string, params any) (json.RawMessage, error) {
	raw, err := json.Marshal(params) // here, as it can be large
	if err != nil {
		return nil, err
	}
	type answer struct {
		res json.RawMessage
		err error
	}
	got := make(chan answer, 1)
	c.askMu.Lock()
	c.asked = append(c.asked, func() {
		m := &proto.Message{Method: method, Params: raw}
		c.request(m, c.asking(m, func(res json.RawMessage, err error) { got <- answer{res, err} }))
	})
	c.askMu.Unlock()
	c.poke()
	select {
	case a := <-got:
		return a.res, a.err
	case <-c.gone:
	}
	select {
	case a := <-got:
		return a.res, a.err
	default:
		return nil, ErrClosed
	}
}

// Do runs work, which may wait for Request, in a goroutine of its own. A later Sync calls done with its error, and GiveUp
// with ErrClosed, as it does for a request. What work made counts only without an error.
func (c *Client) Do(work func() error, done func(error)) {
	if c.out == nil {
		done(ErrClosed)
		return
	}
	c.lastID++
	id := c.lastID
	c.pending[id] = func(_ json.RawMessage, err error) { done(err) }
	go func() {
		defer c.guard()
		err := work()
		c.askMu.Lock()
		c.asked = append(c.asked, func() {
			if done := c.pending[id]; done != nil {
				delete(c.pending, id)
				done(nil, err)
			}
		})
		c.askMu.Unlock()
		c.poke()
	}()
}

func (c *Client) takeAsked() {
	c.askMu.Lock()
	asked := c.asked
	c.asked = nil
	c.askMu.Unlock()
	for _, send := range asked {
		send()
	}
}

// forsake lets all that wait in Request go.
func (c *Client) forsake() {
	c.askMu.Lock()
	defer c.askMu.Unlock()
	select {
	case <-c.gone:
	default:
		close(c.gone)
	}
}
