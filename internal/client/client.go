// Package client keeps a program's side of the connection to a session: a copy
// of the state and the screens, and the order of everything the user does. It
// draws nothing and knows no terminal.
//
// All methods but Request belong to one goroutine, usually that of the user interface. It
// waits for Wake and then calls Sync. What the server sends stays unread in
// the connection while that goroutine is busy, and the server sums up what it
// could not send, so that a flood of output never queues up here.
package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// maxIncoming is small on purpose, see the package comment.
	maxIncoming = 32
	maxOutgoing = 4096
	// closeTimeout is how long Close waits until the last input is sent.
	closeTimeout = time.Second
)

var (
	// ErrClosed means that the server or the way to it is gone.
	ErrClosed = errors.New("the connection to the session has ended")
	errStuck  = errors.New("the session does not take input any more")
)

// Client is an attached connection.
type Client struct {
	conn *proto.Conn
	wake chan struct{} // capacity 1
	in   chan *proto.Incoming
	out  chan *proto.Message
	sent chan struct{} // closed when the writer has ended

	failMu sync.Mutex
	fail   error // why the connection ended

	askMu sync.Mutex
	asked []func()      // by Request, for the next Sync
	gone  chan struct{} // closed once no Sync answers any more

	lastID   uint64
	pending  map[uint64]func(json.RawMessage, error)
	latest   map[string]*latest
	unknown  map[string]bool // methods the server does not have
	refusal  string          // why the server refused
	copied   string          // by a program, not yet taken
	copiedBy state.ID        // its pane
	rang     bool            // a program rang the bell, not yet taken
	cleared  []state.ID      // panes that were cleared, not yet taken
	ended    []api.Event     // of commands, not yet taken
	told     []api.Event     // see LargeTold, not yet taken

	notices []api.Notification // to show, not yet taken

	session state.Session
	splits  map[state.ID]state.ID // see noteSplits
	panes   map[state.ID]api.Pane
	agents  map[state.ID]string // of spaces and tabs
	git     map[state.ID]api.Git
	folders map[state.ID]api.GitFolder
	paneGit *api.PaneGit // nil until the server has looked
	large   map[largeKey]largeRecord
	folder  map[state.ID]folderRecord
	screens map[state.ID]*screen
	images  proto.ImageStore
	view    api.View
	notice  string
	// windowTitle is the title a script set.
	windowTitle string
	framing     state.Framing
	seq         uint64 // of the state
	lastEvent   uint64 // number of the newest event
	want        uint64 // the state must be at least this new
	reading     int    // state requests under way

	settling uint64 // the state request that shows the effect of the last Act
	paused   bool   // see Pause
	handover bool   // see Handover
	behind   bool   // see LeftBehind
	held     []func()

	uploads []*upload // the first one is under way

	Sudo SudoHeld

	// Texts belongs to internal/client/texts, which imports this package.
	Texts any
}

type screen struct {
	proto.View
	resyncing bool
}

// Attach makes conn a client of the session with room for a tab of the given
// size. In an empty session it creates the first space, whose program starts
// in dir. env tells the server about the surroundings of the person at the
// client. The connection belongs to the client from now on.
func Attach(conn *proto.Conn, size api.Size, dir string, env ...api.ClientEnv) (*Client, error) {
	c, err := start(conn, api.ClientAttach{Size: size}, env)
	if err != nil {
		return nil, err
	}
	c.FirstSpace(dir)
	return c, nil
}

// FirstSpace creates a space in an empty session, whose program starts in dir.
func (c *Client) FirstSpace(dir string) {
	if len(c.session.Spaces) > 0 {
		return
	}
	first := api.SpaceCreate{Name: SpaceName(dir), AutoName: true, Focus: true, Launch: api.Launch{Dir: dir}}
	c.Call(api.MethodSpaceCreate, first, func(_ json.RawMessage, err error) {
		if err != nil {
			c.end(err) // there would be nothing to show
		}
	})
	c.settling = c.readState()
}

func start(conn *proto.Conn, params api.ClientAttach, env []api.ClientEnv) (*Client, error) {
	c := &Client{
		conn: conn, wake: make(chan struct{}, 1),
		in: make(chan *proto.Incoming, maxIncoming), out: make(chan *proto.Message, maxOutgoing),
		sent: make(chan struct{}), gone: make(chan struct{}),
		pending: map[uint64]func(json.RawMessage, error){}, latest: map[string]*latest{}, unknown: map[string]bool{},
		panes: map[state.ID]api.Pane{}, agents: map[state.ID]string{}, git: map[state.ID]api.Git{},
		folders: map[state.ID]api.GitFolder{},
		screens: map[state.ID]*screen{},
	}
	go c.write(c.out)
	var attachErr error
	attached := false
	if len(env) > 0 {
		params.Env = &env[0]
	}
	c.Call(api.MethodClientAttach, params, func(res json.RawMessage, err error) {
		attached = true
		if attachErr = err; err == nil {
			attachErr = c.setState(res)
		}
	})
	for !attached && attachErr == nil {
		in, err := conn.Recv()
		if err != nil {
			attachErr = fmt.Errorf("%w (%w)", ErrClosed, err)
			break
		}
		c.take(in)
	}
	if attachErr != nil {
		close(c.in) // there is no reader yet
		c.Close()
		return nil, attachErr
	}
	go c.read()
	return c, nil
}

// SpaceName names a space after its folder on the server's machine. It is
// empty, for which the server counts, if that has no usable name.
func SpaceName(dir string) string { return state.FolderName(dir) }

// Wake gets a value when Sync has something to do.
func (c *Client) Wake() <-chan struct{} { return c.wake }

func (c *Client) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// guard turns a panic of a goroutine into the end of the connection, so that
// the user interface can put the terminal in order.
func (c *Client) guard() {
	if r := recover(); r != nil {
		c.end(fmt.Errorf("internal error: %v\n%s", r, debug.Stack()))
	}
}

// end notes the first reason for which the connection ended. Closing may wait for
// another process, which must not hold up the user interface. Leave waits for it.
func (c *Client) end(err error) {
	c.failMu.Lock()
	if c.fail == nil {
		c.fail = err
	}
	c.failMu.Unlock()
	c.forsake()
	go func() { _ = c.conn.Close() }()
}

func (c *Client) read() {
	defer func() {
		close(c.in)
		c.poke() // only now Sync can see the end
	}()
	defer c.guard()
	for {
		in, err := c.conn.Recv()
		if err != nil {
			c.end(fmt.Errorf("%w (%w)", ErrClosed, err))
			return
		}
		c.in <- in
		c.poke()
	}
}

func (c *Client) write(out <-chan *proto.Message) {
	defer close(c.sent)
	defer c.guard()
	for m := range out {
		if err := c.conn.Send(m); err != nil {
			c.end(fmt.Errorf("%w (%w)", ErrClosed, err))
			return
		}
	}
}

// Close detaches after what the user did last is sent. The session goes on.
func (c *Client) Close() { c.Leave()() }

// None returns a client without a connection, as if it had been left before it
// learned anything.
func None() *Client {
	gone := make(chan struct{})
	close(gone)
	return &Client{gone: gone}
}

// Leave is Close for a caller that cannot wait: only the function it returns
// waits, and may do so in another goroutine. The client still tells what it knew
// last, sends nothing any more, and answers every request with ErrClosed.
// Whoever waits for an answer is told by GiveUp.
func (c *Client) Leave() (wait func()) {
	if c.out == nil {
		return func() {}
	}
	close(c.out)
	c.out = nil
	c.forsake()
	return c.drain
}

func (c *Client) drain() {
	limit := time.After(closeTimeout)
	in := c.in
	for sending := true; sending; {
		select {
		case _, ok := <-in: // the server takes no input while its answers wait
			if !ok {
				in = nil
			}
		case <-c.sent:
			sending = false
		case <-limit:
			sending = false
		}
	}
	_ = c.conn.Close()
	for range c.in { // ends with the connection
	}
}

// Handover reports whether another server is about to take over the session. The
// connection ends then, at the latest a moment later.
func (c *Client) Handover() bool { return c.handover }

// Sync takes in what has arrived. An error means that the connection is gone.
func (c *Client) Sync() error {
	if c.out == nil {
		return ErrClosed
	}
	for {
		select {
		case in, ok := <-c.in:
			if !ok {
				c.failMu.Lock()
				defer c.failMu.Unlock()
				return c.fail
			}
			c.take(in)
			continue
		default:
		}
		break
	}
	if c.want > c.seq && c.reading == 0 {
		c.readState()
	}
	c.takeAsked()
	return nil
}

func (c *Client) take(in *proto.Incoming) {
	switch m := in.Message; {
	case in.Screen != nil:
		c.takeScreen(in.Screen)
	case in.Image != nil || in.Placements != nil:
		c.takeImages(in)
	case m.Kind == proto.KindEvent:
		c.takeEvent(m)
	case m.Kind == proto.KindResponse:
		done := c.pending[m.ID]
		delete(c.pending, m.ID)
		if done == nil {
			return
		}
		if m.Error != nil {
			done(nil, m.Error)
			return
		}
		done(m.Result, nil)
	}
}
