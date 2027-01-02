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
