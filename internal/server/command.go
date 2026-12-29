// Own commands follow herdr (src/app/custom_commands.rs, src/popup_size.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// maxCommand bounds the text of a command.
const maxCommand = 8 << 10

func init() {
	methods[api.MethodCommandRun] = handle((*client).commandRun)
	methods[api.MethodPopupResize] = handle((*client).popupResize)
	methods[api.MethodPopupClose] = handle((*client).popupClose)
}

// invocation is a command with where it was called.
type invocation struct {
	api.CommandRun
	space, tab state.ID
	active     []string // tells the program about that place
	launch     launch
}

// localStarter starts programs that end with the server.
func (s *Server) localStarter() pty.Starter {
	if s.opts.Starter != nil {
		return s.opts.Starter
	}
	return pty.Native{}
}

func exitCode(res pty.Result) int {
	if res.Signal != 0 {
		return 128 + res.Signal
	}
	return res.ExitCode
}

func (c *client) commandRun(p api.CommandRun) (any, error) {
	if len(p.Command) > maxCommand || strings.TrimSpace(p.Command) == "" || strings.ContainsRune(p.Command, 0) {
		return nil, invalid("command")
	}
	at, err := c.invoked(p)
	if err != nil {
		return nil, err
	}
	switch p.Type {
	case api.CommandBackground:
		return api.CommandStarted{}, c.runBackground(at)
	case api.CommandInPane:
		return c.runInPane(at)
	case api.CommandInPopup:
		return c.openPopup(at)
	}
	return nil, invalid("type of command")
}

// invoked finds where a command was called, and what it starts.
func (c *client) invoked(p api.CommandRun) (invocation, error) {
	at := invocation{CommandRun: p}
	c.s.mu.Lock()
	attached, background := c.attached, c.background
	sp, t, err := c.s.session.FindPane(p.Pane)
	if err == nil {
		at.space, at.tab = sp.ID, t.ID
	}
	c.s.mu.Unlock()
	switch {
	case !attached:
		return at, errNotAttached
	case background:
		return at, errBackground
	case err != nil:
		return at, err
	}
	at.active = []string{
		"QCREW_ACTIVE_SPACE_ID=" + string(at.space),
		"QCREW_ACTIVE_TAB_ID=" + string(at.tab),
		"QCREW_ACTIVE_PANE_ID=" + string(p.Pane),
	}
	at.launch = c.inherit(api.Launch{Command: pty.CommandShell(p.Command)}, p.Pane)
	return at, nil
}

// options are those of a command that is no pane: it gets the place of the
// call as its own.
func (c *client) options(at invocation) pty.Options {
	dir := at.launch.Dir
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = ""
	}
	return pty.Options{
		Command: at.launch.Command, Dir: dir, Version: c.s.opts.Version,
		Env: c.s.withToolPath(append(c.s.paneEnv(at.space, at.tab, at.Pane), at.active...)),
	}
}

// runBackground starts a command and leaves it. It runs in a terminal nobody
// sees, so that all its processes end with it, at the latest with the server.
func (c *client) runBackground(at invocation) error {
	s := c.s
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return errStopping
	}
	s.paneWork.Add(1) // the stop waits for the end of the command
	s.handover.commands++
	s.mu.Unlock()
	term, err := s.localStarter().Start(c.options(at))
	if err != nil {
		s.commandOver()
		s.log.Warn("a command could not be started", "err", cause(err))
		return err
	}
	go func() {
		defer s.commandOver()
		defer s.guard("command")
		drained := make(chan struct{})
		go func() {
			defer close(drained)
			_, _ = io.Copy(io.Discard, term)
		}()
		ended := make(chan pty.Result, 1)
		go func() {
			res, _ := term.Wait()
			ended <- res
		}()
		failed := 0
		select {
		case res := <-ended:
			failed = exitCode(res)
		case <-s.quit:
		}
		if err := term.Kill(); err != nil {
			s.log.Warn("ending a command failed", "err", cause(err))
		}
		<-drained
		if failed != 0 {
			s.mu.Lock()
			defer s.mu.Unlock()
			c.commands = append(c.commands, api.Event{Code: failed, Text: at.Label})
			poke(c.wake)
		}
	}()
	return nil
}

// runInPane opens a pane with the command in a stack beside the one it was called in.
func (c *client) runInPane(at invocation) (any, error) {
	at.launch.Env = at.active
	res, err := c.create(at.launch, true, func(s *state.Session) (*state.Tab, error) {
		_, from, err := s.TabFor(c.id, at.Pane)
		if err != nil {
			return nil, err
		}
		id, err := s.SplitStack(from.Stack, state.Right, 0, "", from.Group)
		if err != nil {
			return nil, err
		}
		_, t, err := s.FindTab(id)
		return t, err
	})
	if err != nil {
		return nil, err
	}
	return api.CommandStarted{Pane: res.(api.Created).Pane}, nil
}

func checkRoom(cols, rows int) error {
	if cols < 1 || rows < 1 || cols > proto.MaxDim || rows > proto.MaxDim {
		return invalid("size %dx%d", cols, rows)
	}
	return nil
}

// openPopup gives the client a terminal of its own with the command.
func (c *client) openPopup(at invocation) (any, error) {
	if err := checkRoom(at.Cols, at.Rows); err != nil {
		return nil, err
	}
	s := c.s
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.stopping:
		return nil, errStopping
	case c.popup != nil:
		return nil, invalid("a popup is open already")
	}
	c.popups++
	id := state.ID("popup:" + string(c.id) + ":" + strconv.Itoa(c.popups))
	l := at.launch
	var p *pane
	l.ended = func(res pty.Result) { c.popupEnded(p, res) }
	p = newPane(s, id, l)
	p.env = c.options(at).Env
	p.setSize(at.Cols, at.Rows, s.session.CellOf(c.id))
	p.setWatchers([]chan struct{}{c.wake})
	p.setFocused(true)
	c.popup = p
	// The client must know the popup before its program can end.
	c.after = func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.stopping && c.popup == p {
			s.paneWork.Add(1)
			go p.run()
		}
	}
	return api.CommandStarted{Pane: id}, nil
}

func (c *client) popupEnded(p *pane, res pty.Result) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if c.popup == p {
		c.dropPopup()
		c.commands = append(c.commands, api.Event{Pane: p.id, Code: exitCode(res)})
		poke(c.wake)
	}
}

// dropPopup closes the popup, if there is one. The caller holds Server.mu.
func (c *client) dropPopup() {
	if c.popup != nil {
		c.popup.close()
		c.popup = nil
	}
}

func (c *client) popupResize(p api.PopupSize) (any, error) {
	if err := checkRoom(p.Cols, p.Rows); err != nil {
		return nil, err
	}
	target, err := c.find(p.Pane)
	if err != nil {
		return nil, err
	}
	c.s.mu.Lock()
	cell := c.s.session.CellOf(c.id)
	c.s.mu.Unlock()
	target.setSize(p.Cols, p.Rows, cell)
	return nil, nil
}

// popupClose does nothing if the popup is gone already.
func (c *client) popupClose(p api.Target) (any, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if c.popup != nil && c.popup.id == p.ID {
		c.dropPopup()
		poke(c.wake)
	}
	return nil, nil
}
