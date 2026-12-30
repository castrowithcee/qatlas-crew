package client

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// latest is a kind of request of which only the newest counts.
type latest struct {
	method string
	params any // nil if nothing waits
}

// Call sends a request. A later Sync calls done with the result, and a client
// that was left at once with ErrClosed.
func (c *Client) Call(method string, params any, done func(json.RawMessage, error)) {
	if c.out == nil {
		done(nil, ErrClosed)
		return
	}
	method, params = c.forServer(method, params)
	m := &proto.Message{Method: method}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			done(nil, err)
			return
		}
		m.Params = b
	}
	c.request(m, c.asking(m, done))
}

// request sends m, which has its method and params.
func (c *Client) request(m *proto.Message, done func(json.RawMessage, error)) {
	c.lastID++
	m.Kind, m.ID = proto.KindRequest, c.lastID
	c.pending[m.ID] = done
	select {
	case c.out <- m:
	default:
		c.end(errStuck)
	}
}

// Send sends a request whose result does not matter.
func (c *Client) Send(method string, params any) {
	c.Call(method, params, func(_ json.RawMessage, err error) { c.note(err) })
}

// Complaint is why the server refused something the user did, "" if err is no
// reason to complain: what went away in the meantime, and input a pane drops
// while its prompt is read or written.
func Complaint(err error) string {
	var e *proto.Error
	if !errors.As(err, &e) {
		return ""
	}
	switch e.Code {
	case api.CodeNotFound, api.CodeNotRunning, api.CodeStopping, api.CodePaneBusy:
		return ""
	}
	return cmp.Or(e.Message, e.Code)
}

func (c *Client) note(err error) {
	c.refusal = cmp.Or(Complaint(err), c.refusal)
}

// Refused returns why the server refused the last request since the last call,
// "" if none was. The text is untrusted.
func (c *Client) Refused() string {
	r := c.refusal
	c.refusal = ""
	return r
}

// SendLatest sends a request of a kind that may come faster than the server
// answers. While one is under way, only the newest is kept, and it always
// reaches the server. A server that does not know the method is not asked
// again, and nothing is said about it.
func (c *Client) SendLatest(kind, method string, params any) {
	if c.out == nil || c.unknown[method] {
		return
	}
	if l := c.latest[kind]; l != nil {
		l.method, l.params = method, params
		return
	}
	c.latest[kind] = &latest{}
	c.Call(method, params, func(_ json.RawMessage, err error) {
		l := c.latest[kind]
		delete(c.latest, kind)
		var e *proto.Error
		if errors.As(err, &e) && e.Code == api.CodeUnknownMethod {
			c.unknown[method] = true
		} else {
			c.note(err)
		}
		if l != nil && l.params != nil {
			c.SendLatest(kind, l.method, l.params)
		}
	})
}

// Flush sends what SendLatest still holds of a kind, so that later requests
// come after it.
func (c *Client) Flush(kind string) {
	if l := c.latest[kind]; l != nil && l.params != nil {
		method, params := l.method, l.params
		l.params = nil
		c.Send(method, params)
	}
}

// Ask sends a request and holds back what Ordered gets until done has run.
func (c *Client) Ask(method string, params any, done func(json.RawMessage, error)) {
	var id uint64
	c.Call(method, params, func(res json.RawMessage, err error) {
		done(res, err)
		if id == c.settling {
			c.settling = 0
			c.release()
		}
	})
	id = c.lastID
	c.settling = id
}

// Act sends a request that may change what the client looks at. Until the
// state shows the effect, Ordered holds everything back.
func (c *Client) Act(method string, params any) {
	c.ActFor(method, params, func(_ json.RawMessage, err error) { c.note(err) })
}

// ActFor is Act for a request whose result matters. done runs before what
// Ordered holds back.
func (c *Client) ActFor(method string, params any, done func(json.RawMessage, error)) {
	c.Call(method, params, done)
	c.settling = c.readState()
}

// Ordered runs fn once the effect of all requests before it is known: what the
// user types right after a split belongs to the new pane. A client that was left
// has nothing to wait for.
func (c *Client) Ordered(fn func()) {
	if (c.settling != 0 || c.paused) && c.out != nil {
		c.held = append(c.held, fn)
		return
	}
	fn()
}

// GiveUp answers all requests under way of a client that was left with
// ErrClosed. What they came to is not known. What Ordered holds back is dropped.
func (c *Client) GiveUp() {
	if c.out != nil {
		return
	}
	c.held = nil
	for _, id := range slices.Sorted(maps.Keys(c.pending)) {
		done := c.pending[id]
		delete(c.pending, id)
		done(nil, ErrClosed)
	}
}

// Pause holds back what Ordered gets until Resume.
func (c *Client) Pause() { c.paused = true }

// Resume ends Pause. It runs first, if that is not nil, before what was held
// back.
func (c *Client) Resume(first func()) {
	c.paused = false
	if first != nil {
		c.held = append([]func(){first}, c.held...)
	}
	c.release()
}

func (c *Client) release() {
	for c.settling == 0 && !c.paused && len(c.held) > 0 {
		fn := c.held[0]
		c.held = c.held[1:]
		fn()
	}
}

// readState asks for the state and returns the number of the request.
func (c *Client) readState() uint64 {
	c.reading++
	var id uint64
	c.Call(api.MethodStateGet, nil, func(res json.RawMessage, err error) {
		c.reading--
		if err == nil {
			err = c.setState(res)
		}
		c.note(err)
		if id == c.settling {
			c.settling = 0
			c.release()
		}
	})
	id = c.lastID
	return id
}

func (c *Client) resync(id state.ID) {
	c.Send(proto.MethodScreenResync, api.Target{ID: id})
}

// Can reports whether the server has a capability.
func (c *Client) Can(capability string) bool { return c.conn != nil && c.conn.Agreed().Has(capability) }

// ServerVersion is the version of qcrew the server runs, empty if it is not known.
func (c *Client) ServerVersion() string {
	if c.conn == nil {
		return ""
	}
	return c.conn.Agreed().Peer
}

// ServerOS is the operating system of the server's machine as in runtime.GOOS,
// empty if an older server does not say.
func (c *Client) ServerOS() string {
	if c.conn == nil {
		return ""
	}
	return c.conn.Agreed().PeerOS
}
