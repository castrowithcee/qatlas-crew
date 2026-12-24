package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Terminal is a connection that shows the terminal of one pane, without a view
// of the session. One goroutine calls Take with what arrives on In, any may
// send.
type Terminal struct {
	conn    *proto.Conn
	pane    state.ID
	lastID  atomic.Uint64
	release atomic.Uint64 // the request that releases, 0 before
	in      chan *proto.Incoming
	done    chan struct{}
	fail    error // why In was closed
	view    proto.View
}

// Update is what an incoming frame or message means.
type Update struct {
	Screen *proto.Screen // the screen as it is now
	// Closed is why the server no longer shows the pane, Released says that
	// the answer to Release came.
	Closed   string
	Released bool
	Refused  string // why the server refused a request, untrusted
}

// OpenTerminal opens the terminal of a pane with terminal.observe, attach or
// control and their arguments. The connection belongs to the Terminal from now
// on.
func OpenTerminal(conn *proto.Conn, pane state.ID, method string, params any) (*Terminal, error) {
	t := &Terminal{conn: conn, pane: pane, in: make(chan *proto.Incoming, maxIncoming), done: make(chan struct{})}
	err := t.Send(method, params)
	for err == nil {
		var in *proto.Incoming
		if in, err = conn.Recv(); err != nil {
			err = fmt.Errorf("%w (%w)", ErrClosed, err)
		} else if m := in.Message; m != nil && m.Kind == proto.KindResponse {
			if m.Error != nil {
				err = m.Error
			}
			break
		}
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	go t.read()
	return t, nil
}

func (t *Terminal) read() {
	defer close(t.in)
	for {
		in, err := t.conn.Recv()
		if err != nil {
			t.fail = fmt.Errorf("%w (%w)", ErrClosed, err)
			return
		}
		select {
		case t.in <- in:
		case <-t.done:
			return
		}
	}
}

// In gets what the server sends. It is closed when the connection ends, Err
// then says why.
func (t *Terminal) In() <-chan *proto.Incoming { return t.in }

// Err is why In was closed.
func (t *Terminal) Err() error { return t.fail }

// Send sends a request. A refusal comes back through Take.
func (t *Terminal) Send(method string, params any) error {
	return t.send(t.lastID.Add(1), method, params)
}

func (t *Terminal) send(id uint64, method string, params any) error {
	m := &proto.Message{Kind: proto.KindRequest, ID: id, Method: method}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		m.Params = b
	}
	return t.conn.Send(m)
}

// Release asks to give the pane back its size. The answer comes through Take.
func (t *Terminal) Release() error {
	id := t.lastID.Add(1)
	t.release.Store(id)
	return t.send(id, api.MethodTerminalRelease, nil)
}

// Take takes in what came from In.
func (t *Terminal) Take(in *proto.Incoming) (Update, error) {
	switch m := in.Message; {
	case in.Screen != nil:
		if err := t.view.Apply(in.Screen); err != nil {
			// Sending may block while the server waits for In to be read.
			go func() { _ = t.Send(proto.MethodScreenResync, api.Target{ID: t.pane}) }()
			return Update{}, nil
		}
		return Update{Screen: t.view.Screen()}, nil
	case m == nil:
	case m.Kind == proto.KindResponse && m.ID == t.release.Load():
		return Update{Released: true}, nil
	case m.Kind == proto.KindResponse && m.Error != nil:
		return Update{Refused: m.Error.Error()}, nil
	case m.Kind == proto.KindEvent && m.Method == api.EventTerminalClosed:
		var e api.Event
		if err := json.Unmarshal(m.Params, &e); err != nil {
			return Update{}, errors.New("the server sent an unreadable event")
		}
		return Update{Closed: e.Text}, nil
	}
	return Update{}, nil
}

// Close ends the connection, which releases the pane as well.
func (t *Terminal) Close() {
	close(t.done)
	_ = t.conn.Close()
}
