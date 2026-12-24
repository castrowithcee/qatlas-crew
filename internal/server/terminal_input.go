// Input of a terminal that shows one pane follows herdr
// (src/server/pane_input.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"bytes"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

var (
	pasteStart = []byte("\x1b[200~")
	pasteEnd   = []byte("\x1b[201~")
)

func init() {
	methods[api.MethodTerminalInput] = handle((*client).terminalInput)
	methods[api.MethodTerminalResize] = handle((*client).terminalResize)
	methods[api.MethodTerminalScroll] = handle((*client).terminalScroll)
	methods[api.MethodTerminalMouse] = handle((*client).terminalMouse)
	methods[api.MethodTerminalRelease] = handle((*client).terminalRelease)
}

// controlled returns the pane whose terminal the connection controls. Acting on
// it changes no view and no focus.
func (c *client) controlled() (*pane, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	t := c.terminal
	if t == nil || !t.writer || c.s.panes[t.pane.id] != t.pane {
		return nil, invalid("the connection controls no terminal")
	}
	return t.pane, nil
}

func (c *client) terminalInput(p api.TerminalInput) (any, error) {
	if len(p.Data) > maxPaste {
		return nil, proto.ErrFrameTooLarge
	}
	target, err := c.controlled()
	if err != nil {
		return nil, err
	}
	out := p.Data
	// Without an emulator there is no view to move and no mode to follow.
	_ = target.withEmulator(func(emu *vt.Emulator) error {
		follow(emu)
		text, ok := pasted(p.Data)
		if !ok {
			return nil
		}
		encoded, err := emu.EncodePaste(string(text), inputTarget())
		if err == nil {
			out = encoded
		}
		return nil
	})
	target.markSent()
	return nil, target.input(out)
}

// pasted returns the text of data that is one bracketed paste and nothing else.
func pasted(data []byte) ([]byte, bool) {
	text, ok := bytes.CutPrefix(data, pasteStart)
	if !ok {
		return nil, false
	}
	text, ok = bytes.CutSuffix(text, pasteEnd)
	return text, ok && !bytes.Contains(text, pasteEnd)
}

func (c *client) terminalResize(p api.Size) (any, error) {
	if err := checkRoom(p.Cols, p.Rows); err != nil {
		return nil, err
	}
	target, err := c.controlled()
	if err != nil {
		return nil, err
	}
	target.setDirect(p.Cols, p.Rows, p.Cell)
	return nil, nil
}

func checkScroll(p api.TerminalScroll) error {
	switch {
	case p.Direction != api.Up && p.Direction != api.Down:
		return invalid("direction")
	case p.Source != "" && p.Source != api.ScrollWheel && p.Source != api.ScrollPageKey:
		return invalid("source")
	case p.Lines < 1 || p.Lines > maxScroll:
		return invalid("scroll by %d", p.Lines)
	}
	return checkCell(p.Col, p.Row)
}

func (c *client) terminalScroll(p api.TerminalScroll) (any, error) {
	if err := checkScroll(p); err != nil {
		return nil, err
	}
	target, err := c.controlled()
	if err != nil {
		return nil, err
	}
	var out []byte
	err = target.withEmulator(func(emu *vt.Emulator) error {
		out, err = scrollBytes(emu, p)
		return err
	})
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return nil, target.input(out)
}

// scrollBytes scrolls the scrollback, or returns what the program gets for the
// wheel or the page key, as herdr routes them.
func scrollBytes(emu *vt.Emulator, p api.TerminalScroll) ([]byte, error) {
	button, key, lines := api.WheelDown, api.KeyPageDown, p.Lines
	if p.Direction == api.Up {
		button, key, lines = api.WheelUp, api.KeyPageUp, -lines
	}
	if p.Source == api.ScrollPageKey {
		if scrollbackKeys(emu.Modes()) {
			emu.ScrollBy(lines)
			return nil, nil
		}
		return encodeKeys(emu, []api.Key{{Code: key}})
	}
	res, err := emu.Wheel(vt.Mouse{
		Button: vt.MouseButton(button), Mods: vt.Mods(p.Mods), Col: uint16(p.Col), Row: uint16(p.Row),
	}, inputTarget())
	switch {
	case err != nil:
		return nil, err
	case res.Route == vt.WheelScrollback:
		emu.ScrollBy(lines)
		return nil, nil
	}
	follow(emu)
	return res.Bytes, nil
}

// terminalMouse gives the event to the program, and drops it if that wants no
// mouse.
func (c *client) terminalMouse(p api.TerminalMouse) (any, error) {
	m := api.PaneMouse{Action: p.Action, Button: p.Button, Mods: p.Mods, Col: p.Col, Row: p.Row}
	if err := checkMouse(m); err != nil {
		return nil, err
	}
	if m.Button >= api.WheelUp {
		return nil, invalid("the wheel is terminal.scroll")
	}
	target, err := c.controlled()
	if err != nil {
		return nil, err
	}
	var out []byte
	err = target.withEmulator(func(emu *vt.Emulator) error {
		out, _, err = routeMouse(emu, m, c.s.scrollLines())
		return err
	})
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return nil, target.input(out)
}

func (c *client) terminalRelease(none) (any, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if c.terminal == nil {
		return nil, invalid("the connection has no terminal")
	}
	c.releaseTerminal()
	c.terminal.closed, c.terminal.told = "detached", true
	return nil, nil
}
