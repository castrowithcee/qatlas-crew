package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var (
	errUnknownMethod = errors.New("unknown method")
	errNotAttached   = errors.New("the client is not attached")
	errNotRunning    = errors.New("the pane has no running program")
	errStopping      = errors.New("the server is stopping")
)

var errorCodes = []struct {
	err  error
	code string
}{
	{state.ErrNotFound, api.CodeNotFound},
	{state.ErrInvalid, api.CodeInvalid},
	{errUnknownMethod, api.CodeUnknownMethod},
	{errNotAttached, api.CodeNotAttached},
	{pty.ErrInputFull, api.CodeInputFull},
	{pty.ErrClosed, api.CodeNotRunning},
	{errNotRunning, api.CodeNotRunning},
	{errStopping, api.CodeStopping},
	{proto.ErrFrameTooLarge, api.CodeTooLarge},
}

// maxErrorText bounds error texts, which may quote what the client sent.
const maxErrorText = 512

func wireError(err error) *proto.Error {
	for _, c := range errorCodes {
		if errors.Is(err, c.err) {
			return &proto.Error{Code: c.code, Message: truncate(err.Error(), maxErrorText)}
		}
	}
	return &proto.Error{Code: api.CodeInternal}
}

type handler func(*client, json.RawMessage) (any, error)

// handle adapts a method with typed arguments.
func handle[P any](fn func(*client, P) (any, error)) handler {
	return func(c *client, raw json.RawMessage) (any, error) {
		var p P
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, fmt.Errorf("%w: %v", state.ErrInvalid, err)
			}
		}
		return fn(c, p)
	}
}

type none struct{}

var methods = map[string]handler{
	api.MethodServerStop:     handle((*client).serverStop),
	api.MethodStateGet:       handle((*client).stateGet),
	api.MethodClientAttach:   handle((*client).attach),
	api.MethodClientResize:   handle((*client).resize),
	api.MethodSpaceCreate:    handle((*client).spaceCreate),
	api.MethodSpaceClose:     onSession(false, func(s *state.Session, _ *client, id state.ID) error { return s.CloseSpace(id) }),
	api.MethodSpaceSelect:    onSession(true, func(s *state.Session, c *client, id state.ID) error { return s.SelectSpace(c.id, id) }),
	api.MethodTabCreate:      handle((*client).tabCreate),
	api.MethodTabClose:       onSession(false, func(s *state.Session, _ *client, id state.ID) error { return s.CloseTab(id) }),
	api.MethodTabSelect:      onSession(true, func(s *state.Session, c *client, id state.ID) error { return s.SelectTab(c.id, id) }),
	api.MethodPaneSplit:      handle((*client).paneSplit),
	api.MethodPaneClose:      onSession(false, func(s *state.Session, _ *client, id state.ID) error { return s.ClosePane(id) }),
	api.MethodPaneFocus:      onSession(true, func(s *state.Session, c *client, id state.ID) error { return s.FocusPane(c.id, id) }),
	api.MethodPaneInput:      handle((*client).paneInput),
	proto.MethodScreenResync: handle((*client).screenResync),
}

// onSession is a method that is one operation of the session on one object.
func onSession(view bool, fn func(*state.Session, *client, state.ID) error) handler {
	return handle(func(c *client, p api.Target) (any, error) {
		return nil, c.s.update(launch{}, func() error {
			if view && !c.attached {
				return errNotAttached
			}
			return fn(c.s.session, c, p.ID)
		})
	})
}

func encode(v any) json.RawMessage {
	b, _ := json.Marshal(v) // the types of package api always encode
	return b
}

// answer runs a request and sends its response.
func (c *client) answer(m *proto.Message) error {
	reply := &proto.Message{Kind: proto.KindResponse, ID: m.ID}
	h, ok := methods[m.Method]
	if !ok {
		h = func(*client, json.RawMessage) (any, error) { return nil, errUnknownMethod }
	}
	switch res, err := h(c, m.Params); {
	case err != nil:
		reply.Error = wireError(err)
	case res != nil:
		reply.Result = encode(res)
	}
	err := c.conn.Send(reply)
	if errors.Is(err, proto.ErrFrameTooLarge) {
		reply.Result, reply.Error = nil, wireError(err)
		err = c.conn.Send(reply)
	}
	return err
}

func (c *client) serverStop(none) (any, error) {
	c.s.log.Info("stop requested", "client", c.id)
	c.after = c.s.Stop
	return nil, nil
}

func (c *client) stateGet(none) (any, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	return encode(c.s.snapshot(c)), nil
}

func (c *client) attach(p api.Size) (any, error) {
	if err := checkSize(p); err != nil {
		return nil, err
	}
	var res json.RawMessage
	err := c.s.update(launch{}, func() error {
		if err := c.s.session.Attach(c.id, p.Cols, p.Rows); err != nil {
			return err
		}
		if !c.attached {
			c.attached = true
			c.s.inherit(c)
			c.s.look(false)
			c.seq = c.s.session.EventSeq
		}
		c.s.active = c
		poke(c.s.gitWake)
		res = encode(c.s.snapshot(c))
		return nil
	})
	if err == nil && !c.sending {
		c.sending = true
		// The state must reach the client before the first event.
		c.after = func() {
			c.s.clientWork.Add(1)
			go c.send()
		}
	}
	return res, err
}

func (c *client) resize(p api.Size) (any, error) {
	if err := checkSize(p); err != nil {
		return nil, err
	}
	return nil, c.s.update(launch{}, func() error {
		if !c.attached {
			return errNotAttached
		}
		return c.s.session.SetSize(c.id, p.Cols, p.Rows)
	})
}

// create runs fn, which adds a pane and returns its ID or that of the space or
// tab it is in, and shows it to the client if asked.
func (c *client) create(l launch, focus bool, fn func(*state.Session) (*state.Tab, state.ID, error)) (any, error) {
	if err := checkLaunch(l.Launch); err != nil {
		return nil, err
	}
	var out api.Created
	err := c.s.update(l, func() error {
		if focus && !c.attached {
			return errNotAttached
		}
		t, id, err := fn(c.s.session)
		if err != nil {
			return err
		}
		sp, _, err := c.s.session.FindTab(t.ID)
		if err != nil {
			return err
		}
		out = api.Created{Space: sp.ID, Tab: t.ID, Pane: id}
		if focus {
			return c.s.session.FocusPane(c.id, id)
		}
		return nil
	})
	return out, err
}

func (c *client) spaceCreate(p api.SpaceCreate) (any, error) {
	if err := checkName(p.Name); err != nil {
		return nil, err
	}
	return c.create(launch{Launch: p.Launch}, p.Focus, func(s *state.Session) (*state.Tab, state.ID, error) {
		sp, err := s.FindSpace(s.NewSpace(p.Name, ""))
		if err != nil {
			return nil, "", err
		}
		return sp.Tabs[0], sp.Tabs[0].PaneIDs()[0], nil
	})
}

func (c *client) tabCreate(p api.TabCreate) (any, error) {
	if err := checkName(p.Name); err != nil {
		return nil, err
	}
	return c.create(c.inherit(p.Launch, c.focused()), p.Focus, func(s *state.Session) (*state.Tab, state.ID, error) {
		id, err := s.NewTab(p.Space, p.Name, "")
		if err != nil {
			return nil, "", err
		}
		_, t, err := s.FindTab(id)
		if err != nil {
			return nil, "", err
		}
		return t, t.PaneIDs()[0], nil
	})
}

var directions = map[string]state.Direction{
	api.Left: state.Left, api.Right: state.Right, api.Up: state.Up, api.Down: state.Down,
}

// inherit starts the program in the directory of another pane unless it is
// given one.
func (c *client) inherit(l api.Launch, from state.ID) launch {
	out := launch{Launch: l}
	if p := c.s.pane(from); l.Dir == "" && p != nil {
		out.Dir, out.inheritedDir = p.information().Dir, true
	}
	return out
}

// focused returns the pane the client has focused, empty if there is none.
func (c *client) focused() state.ID {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	v, _ := c.s.session.View(c.id)
	return v.Pane
}

func (c *client) paneSplit(p api.PaneSplit) (any, error) {
	return c.create(c.inherit(p.Launch, p.Pane), p.Focus, func(s *state.Session) (*state.Tab, state.ID, error) {
		id, err := s.SplitPane(p.Pane, directions[p.Direction], p.Ratio)
		if err != nil {
			return nil, "", err
		}
		_, t, err := s.FindPane(id)
		return t, id, err
	})
}

func (s *Server) pane(id state.ID) *pane {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.panes[id]
}

// acting finds the pane a client acts on. Acting makes the client the one that
// decides the size of the tab it looks at.
func (c *client) acting(id state.ID) (*pane, error) {
	var target *pane
	err := c.s.update(launch{}, func() error {
		_, t, err := c.s.session.FindPane(id)
		if err != nil {
			return err
		}
		target = c.s.panes[id]
		if v, err := c.s.session.View(c.id); err == nil {
			c.s.active = c
			if v.Tab == t.ID {
				return c.s.session.Touch(c.id)
			}
		}
		return nil
	})
	return target, err
}

func (c *client) paneInput(p api.PaneInput) (any, error) {
	target, err := c.acting(p.Pane)
	if err != nil {
		return nil, err
	}
	return nil, target.send(p.Data)
}

func (c *client) screenResync(p api.Target) (any, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if !c.attached {
		return nil, errNotAttached
	}
	if c.s.panes[p.ID] == nil {
		return nil, fmt.Errorf("%w: pane %q", state.ErrNotFound, truncate(string(p.ID), 64))
	}
	c.resync[p.ID] = true
	poke(c.wake)
	return nil, nil
}

// truncate cuts s to at most n bytes of valid UTF-8.
func truncate(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(s, "")
}
