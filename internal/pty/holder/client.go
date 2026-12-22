package holder

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// MaxState is the largest state Checkpoint accepts.
const MaxState = maxFrame

// Client is connected to a host. While it is open, the host does not end for
// being idle.
type Client struct {
	addr    string
	version string // program version of this side
	host    string
	l       *link
}

// Connect connects to the host at addr, an address of proto.Dial. version is
// the program version the host sees. Without a common protocol version the
// error is ErrVersion.
func Connect(addr, version string) (*Client, error) {
	c := &Client{addr: addr, version: version}
	cn, host, err := c.dial()
	if err != nil {
		return nil, err
	}
	c.host, c.l = host, newLink(cn)
	c.l.run(func(frameType, []byte, *message) {})
	return c, nil
}

func (c *Client) dial() (*conn, string, error) {
	rw, err := proto.Dial(c.addr)
	if err != nil {
		return nil, "", err
	}
	cn := &conn{rw: rw}
	host, err := cn.hello(c.version)
	if err != nil {
		cn.close()
		return nil, "", err
	}
	return cn, host, nil
}

// HostVersion is the program version of the host, which can be older or newer
// than this program.
func (c *Client) HostVersion() string { return c.host }

// Done is closed when the connection is gone, usually because the host ended.
func (c *Client) Done() <-chan struct{} { return c.l.done }

// Close closes this connection. Terminals have their own and stay.
func (c *Client) Close() { c.l.close() }

// Program is a program the host holds.
type Program struct {
	Key    string
	Ended  bool
	Result pty.Result // once it has ended
}

// List returns the programs of the host in the order of their start. One that
// has ended stays until it is killed through a Terminal.
func (c *Client) List() ([]Program, error) {
	r, err := c.l.call(&message{Op: "list"})
	if err != nil {
		return nil, err
	}
	var out []Program
	for _, w := range r.Programs {
		p := Program{Key: w.Key, Ended: w.Exit != nil}
		if p.Ended {
			p.Result, _ = w.Exit.result()
		}
		out = append(out, p)
	}
	return out, nil
}

// Stop kills all programs and ends the host. It returns when no program is
// left and the host has closed the connection. Its process ends right after.
func (c *Client) Stop() error {
	if _, err := c.l.call(&message{Op: "stop"}); err != nil {
		return err
	}
	<-c.l.done
	return nil
}

// Starter returns a pty.Starter whose programs get key. A second program can
// only start after the first was killed.
func (c *Client) Starter(key string) pty.Starter { return starter{c, key} }

type starter struct {
	c   *Client
	key string
}

func (s starter) Start(opts pty.Options) (pty.Terminal, error) {
	t, err := s.c.Start(s.key, opts)
	if err != nil {
		return nil, err // not a nil *Terminal in an interface
	}
	return t, nil
}

// Start starts a program in the host as pty.Start would, except that the
// program gets the environment of the host as its base. key names the program
// for List and Attach. With ErrKeyInUse the host has a program with that key.
// While the host stops, the error is ErrStopping or ErrDisconnected.
func (c *Client) Start(key string, opts pty.Options) (*Terminal, error) {
	// The host has a working directory of its own.
	dir, err := filepath.Abs(opts.Dir)
	if err != nil {
		if opts.Dir != "" {
			return nil, err
		}
		dir = ""
	}
	cn, _, err := c.dial()
	if err != nil {
		return nil, err
	}
	launch := &wireLaunch{
		Command: opts.Command, Dir: dir, Env: opts.Env, Size: wireSize(opts.Size), Version: opts.Version,
	}
	if _, err := cn.ask(&message{Op: "start", ID: 1, Key: key, Launch: launch}); err != nil {
		cn.close()
		return nil, err
	}
	return newTerminal(cn, 0), nil
}

// Step is one part of a history: either output or a new size.
type Step struct {
	Data []byte
	Size pty.Size // zero for output
}

// Replay is what a program printed before Attach. The screen is State at
// size Size, then Steps in their order.
type Replay struct {
	// State is what the last Checkpoint stored for position Pos, empty
	// without one: then the steps begin on an empty screen.
	State []byte
	Size  pty.Size
	Pos   uint64
	// Lost is the number of bytes missing between Pos and the first step,
	// because the history was full. The first step can then begin in the
	// middle of a character or a control sequence.
	Lost  uint64
	Steps []Step
	// End is the position after the last step. Terminal.Read continues there.
	End uint64
	// Withheld is true if the client before did not confirm its replay before
	// its connection ended. State and Steps are then empty and gone for good,
	// because they may be what ended it.
	Withheld bool
}

// Attach connects to a program of the host and returns what it printed so
// far. A client that is attached to the same program loses its connection.
// The caller has to call Terminal.Confirm once it has processed the replay.
// Without a program with that key the error is ErrNoProgram.
func (c *Client) Attach(key string) (*Terminal, *Replay, error) {
	cn, _, err := c.dial()
	if err != nil {
		return nil, nil, err
	}
	r, err := cn.attach(key)
	if err != nil {
		cn.close()
		return nil, nil, err
	}
	return newTerminal(cn, r.End), r, nil
}

func (c *conn) attach(key string) (*Replay, error) {
	m, err := c.ask(&message{Op: "attach", ID: 1, Key: key})
	if err != nil {
		return nil, err
	}
	if m.Replay == nil {
		return nil, fmt.Errorf("%w: attach without a replay", errProtocol)
	}
	w := m.Replay
	r := &Replay{Size: pty.Size(w.Size), Pos: w.Pos, Lost: w.Lost, Withheld: w.Withheld}
	for {
		t, b, err := c.read(maxFrame)
		if err != nil {
			return nil, lost(err)
		}
		switch t {
		case frameState:
			r.State = b
		case frameHistory:
			r.Steps = append(r.Steps, Step{Data: b})
		case frameControl:
			m, err := decode(b)
			if err != nil {
				return nil, err
			}
			switch m.Op {
			case "size":
				r.Steps = append(r.Steps, Step{Size: m.size()})
			case "live":
				r.End = m.Pos
				return r, nil
			}
		}
	}
}

// ask sends the first request of a connection and waits for its reply.
func (c *conn) ask(m *message) (*message, error) {
	if err := c.send(m); err != nil {
		return nil, lost(err)
	}
	for {
		t, b, err := c.read(maxFrame)
		if err != nil {
			return nil, lost(err)
		}
		if t != frameControl {
			continue
		}
		r, err := decode(b)
		if err != nil {
			return nil, err
		}
		if r.Op == "reply" && r.ID == m.ID {
			return r, r.Error.decode()
		}
	}
}

// lost marks a failure of the connection.
func lost(err error) error {
	if errors.Is(err, errProtocol) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrDisconnected, err)
}
