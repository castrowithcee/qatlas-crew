package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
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
	{errBackground, api.CodeBackground},
	{pty.ErrInputFull, api.CodeInputFull},
	{pty.ErrClosed, api.CodeNotRunning},
	{errNotRunning, api.CodeNotRunning},
	{errStopping, api.CodeStopping},
	{errGitRuns, api.CodeBusy},
	{errCommandRuns, api.CodeBusy},
	{proto.ErrFrameTooLarge, api.CodeTooLarge},
}

// maxErrorText bounds error texts, which may quote what the client sent.
const maxErrorText = 512

func wireError(err error) *proto.Error {
	var pe *promptError
	if errors.As(err, &pe) {
		return pe.wire()
	}
	var shared *sharedQuestion
	if errors.As(err, &shared) {
		return shared.wire()
	}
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
		if err := api.CheckValues(p); err != nil {
			return nil, invalid("%v", err)
		}
		return fn(c, p)
	}
}

type none struct{}

var methods = map[string]handler{
	api.MethodServerStop:      handle((*client).serverStop),
	api.MethodServerHandover:  handle((*client).serverHandover),
	api.MethodStateGet:        handle((*client).stateGet),
	api.MethodClientAttach:    handle((*client).attach),
	api.MethodClientResize:    handle((*client).resize),
	api.MethodSpaceCreate:     handle((*client).spaceCreate),
	api.MethodSpaceClose:      onSession(func(s *state.Session, id state.ID) error { return s.CloseSpace(id) }),
	api.MethodSpacePin:        onSession(func(s *state.Session, id state.ID) error { return s.PinSpace(id, true) }),
	api.MethodSpaceUnpin:      onSession(func(s *state.Session, id state.ID) error { return s.PinSpace(id, false) }),
	api.MethodSpaceSelect:     onView(func(s *state.Session, v state.ClientID, id state.ID) error { return s.SelectSpace(v, id) }),
	api.MethodTabCreate:       handle((*client).tabCreate),
	api.MethodTabClose:        onClose(func(s *state.Session, id state.ID) error { return s.CloseTab(id) }),
	api.MethodTabSelect:       onView(func(s *state.Session, v state.ClientID, id state.ID) error { return s.SelectTab(v, id) }),
	api.MethodPaneSplit:       handle((*client).paneSplit),
	api.MethodPaneClose:       onClose(func(s *state.Session, id state.ID) error { return s.ClosePane(id) }),
	api.MethodPaneFocus:       onView(func(s *state.Session, v state.ClientID, id state.ID) error { return s.FocusPane(v, id) }),
	api.MethodPaneInput:       handle((*client).paneInput),
	proto.MethodScreenResync:  handle((*client).screenResync),
	api.MethodPaneReportAgent: handle((*client).paneReportAgent),
}

// onSession is a method that is one operation of the session on one object.
func onSession(fn func(*state.Session, state.ID) error) handler {
	return handle(func(c *client, p api.Target) (any, error) {
		return nil, c.s.update(launch{}, func() error { return fn(c.s.session, p.ID) })
	})
}

// onClose is like onSession for an operation that closes panes.
func onClose(fn func(*state.Session, state.ID) error) handler {
	return handle(func(c *client, p api.Target) (any, error) {
		return nil, c.s.update(launch{by: c}, func() error { return fn(c.s.session, p.ID) })
	})
}

// onView is like onSession for an operation on a view.
func onView(fn func(*state.Session, state.ClientID, state.ID) error) handler {
	return handle(func(c *client, p api.Target) (any, error) {
		return nil, c.s.update(launch{}, func() error {
			v, err := c.viewer()
			if err != nil {
				return err
			}
			return fn(c.s.session, v, p.ID)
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
	res, err := h(c, m.Params)
	if fn, ok := res.(deferred); ok {
		c.answerLater(reply, fn)
		return nil
	}
	switch {
	case err != nil:
		reply.Error = wireError(err)
	case res != nil:
		reply.Result = encode(res)
	}
	err = c.conn.Send(reply)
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

func (c *client) attach(p api.ClientAttach) (any, error) {
	if err := checkSize(p.Size); err != nil {
		return nil, err
	}
	if err := checkClientEnv(p.Env); err != nil {
		return nil, err
	}
	if p.Env != nil {
		c.env = p.Env
	}
	res, err := c.switchTo(p.Background, func() error {
		if c.subscribed {
			return invalid("the connection gets events already")
		}
		if err := c.s.session.Join(c.id, p.Cols, p.Rows); err != nil {
			return err
		}
		if err := c.s.session.SetCell(c.id, p.Cell); err != nil {
			return err
		}
		if err := c.s.session.SetOneTab(c.id, p.OneTab); err != nil {
			return err
		}
		if !c.attached {
			c.attached = true
			c.s.inherit(c)
		}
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
		if err := c.s.session.SetSize(c.id, p.Cols, p.Rows); err != nil {
			return err
		}
		if err := c.s.session.SetCell(c.id, p.Cell); err != nil {
			return err
		}
		return c.s.session.SetOneTab(c.id, p.OneTab)
	})
}

// create runs fn, which adds a pane and returns its ID or that of the space or
// tab it is in, and shows it to the client if asked.
func (c *client) create(l launch, focus bool, fn func(*state.Session) (*state.Tab, error)) (any, error) {
	if err := checkLaunch(l.Launch); err != nil {
		return nil, err
	}
	var out api.Created
	script := false
	err := c.s.update(l, func() error {
		script = !c.attached
		var viewer state.ClientID
		if focus {
			v, err := c.viewer()
			if err != nil {
				return err
			}
			viewer = v
		}
		t, err := fn(c.s.session)
		if err != nil {
			return err
		}
		sp, _, err := c.s.session.FindTab(t.ID)
		if err != nil {
			return err
		}
		out = api.Created{Space: sp.ID, Tab: t.ID, Pane: t.Pane.ID}
		if focus {
			return c.s.session.FocusPane(viewer, t.Pane.ID)
		}
		return nil
	})
	if script && err == nil {
		if p := c.s.pane(out.Pane); p != nil {
			p.markCreated()
		}
	}
	return out, err
}

func (c *client) spaceCreate(p api.SpaceCreate) (any, error) {
	if err := checkName(p.Name); err != nil {
		return nil, err
	}
	from := c.place(p.Launch, "")
	auto, name := p.AutoName || p.Name == "", p.Name
	if auto {
		name = startName(from.Dir)
	}
	return c.create(from, p.Focus, func(s *state.Session) (*state.Tab, error) {
		newSpace := s.NewSpace
		if auto {
			newSpace = s.NewAutoSpace
		}
		sp, err := s.FindSpace(newSpace(name, ""))
		if err != nil {
			return nil, err
		}
		return sp.Tabs[0], nil
	})
}

func (c *client) tabCreate(p api.TabCreate) (any, error) {
	if err := checkName(p.Name); err != nil {
		return nil, err
	}
	space := p.Space
	if p.Stack != "" {
		var err error
		if space, err = c.stackSpace(p.Stack, p.Space); err != nil {
			return nil, err
		}
	} else if space == "" {
		space = c.lastSpace()
	}
	from := c.place(p.Launch, space)
	if dir := c.groupDir(p.Group, ""); dir != "" && p.Dir == "" {
		from = launch{Launch: from.Launch, inheritedDir: true}
		from.Dir = dir
	}
	return c.create(from, p.Focus, func(s *state.Session) (*state.Tab, error) {
		newTab := func() (state.ID, error) { return s.NewTab(space, p.Name, p.Group) }
		if p.Stack != "" {
			newTab = func() (state.ID, error) { return s.NewTabIn(p.Stack, p.Name, p.Group) }
		}
		id, err := newTab()
		if err != nil {
			return nil, err
		}
		_, t, err := s.FindTab(id)
		if err != nil {
			return nil, err
		}
		return t, nil
	})
}

var directions = map[string]state.Direction{
	api.Left: state.Left, api.Right: state.Right, api.Up: state.Up, api.Down: state.Down,
}

// inherit starts the program in the folder of another tab, by its Key, unless it
// is given one.
func (c *client) inherit(l api.Launch, from state.ID) launch {
	out := launch{Launch: l}
	if at := c.s.folderAt(from); l.Dir == "" && at.known() {
		out.Dir, out.inheritedDir = at.read(), true
	}
	return out
}

// focused returns the tab the client looks at, empty if there is none.
func (c *client) focused() state.ID {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	v, _ := c.s.session.View(c.id)
	return v.Tab
}

func (c *client) paneSplit(p api.PaneSplit) (any, error) {
	from := c.splitLaunch(p.Launch, p.Pane)
	return c.create(from, p.Focus, func(s *state.Session) (*state.Tab, error) {
		id, err := s.SplitPane(p.Pane, directions[p.Direction], p.Ratio)
		if err != nil {
			return nil, err
		}
		_, t, err := s.FindPane(id)
		return t, err
	})
}

// splitLaunch is how the program of a pane next to another tab starts, which is named
// by its Key.
func (c *client) splitLaunch(l api.Launch, key state.ID) launch {
	from := c.inherit(l, key)
	if l.Dir == "" && c.s.terminalSettings().NewCwd != config.CwdFollow {
		from.Dir, from.inheritedDir = c.s.newDir(""), true
	}
	// In a worktree the new pane starts where the split one is, unless that is outside of it.
	if dir := c.groupDir("", key); dir != "" && l.Dir == "" && !within(dir, from.Dir) {
		from.Dir, from.inheritedDir = dir, true
	}
	return from
}

// groupDir is the folder of the worktree of the group, or of the group of the tab with the Key, "" without one.
func (c *client) groupDir(group, key state.ID) string {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if key != "" {
		if _, t, err := c.s.session.FindKey(key); err == nil {
			group = t.Group
		}
	}
	if _, g, err := c.s.session.FindPlace(group); err == nil && g != nil && validDir(g.Path) {
		return g.Path
	}
	return ""
}

func (s *Server) pane(id state.ID) *pane {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.panes[id]
}

// livePane is pane with the reason if there is none.
func (s *Server) livePane(id state.ID) (*pane, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.panes[id]; p != nil {
		return p, nil
	}
	return nil, s.noPane(id)
}

// acting finds the pane a client acts on. Acting makes the client the one that
// decides the size of the space it looks at, and the pane has its size from there.
func (c *client) acting(id state.ID) (*pane, error) {
	var target *pane
	script := false
	err := c.s.update(launch{}, func() error {
		if c.background {
			return errBackground
		}
		script = !c.attached
		if c.popup != nil && c.popup.id == id {
			target, c.s.active = c.popup, c
			return nil
		}
		if _, _, err := c.s.session.FindPane(id); err != nil {
			return err
		}
		target = c.s.panes[id]
		if c.s.session.TouchPane(c.id, id) == nil { // it has a view
			c.s.active = c
		}
		return nil
	})
	if script && err == nil {
		target.markSent() // before the input goes to the program
	}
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
	switch {
	case c.background: // it asked before it went
		return nil, nil
	case !c.attached && c.terminal == nil:
		return nil, errNotAttached
	}
	if c.s.panes[p.ID] == nil && (c.popup == nil || c.popup.id != p.ID) {
		return nil, c.s.noPane(p.ID)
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
