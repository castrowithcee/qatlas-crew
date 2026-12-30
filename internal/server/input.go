// Input handling follows herdr (src/server/pane_input.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	maxPaste   = 1 << 20
	maxKeyText = 64
	maxRepeat  = 256
	maxKeys    = 256 // in one request
)

func init() {
	methods[api.MethodPaneKey] = handle((*client).paneKey)
	methods[api.MethodPaneMouse] = handle((*client).paneMouse)
	methods[api.MethodPanePaste] = handle((*client).panePaste)
	methods[api.MethodClientFocus] = handle((*client).clientFocus)
	methods[api.MethodClientTheme] = handle((*client).clientTheme)
}

// inputTarget is the kind of pseudoterminal the programs of this server have.
func inputTarget() vt.Target {
	if runtime.GOOS == "windows" {
		return vt.TargetConPTY
	}
	return vt.TargetUnix
}

func checkKey(k api.Key) error {
	switch {
	case k.Code < api.KeyRune || k.Code > api.KeyF25:
		return invalid("key code %d", k.Code)
	case k.Code == api.KeyRune && (k.Rune <= 0 || !utf8.ValidRune(k.Rune)):
		return invalid("key without a character")
	case k.Shifted != 0 && !utf8.ValidRune(k.Shifted):
		return invalid("shifted character")
	case len(k.Text) > maxKeyText || k.Repeat > maxRepeat:
		return invalid("key text or repeat too large")
	case k.Action < api.KeyPress || k.Action > api.KeyRelease:
		return invalid("key action %d", k.Action)
	case k.Mods >= api.ModMeta<<1:
		return invalid("modifiers %#x", k.Mods)
	}
	return nil
}

// vtKey converts a key. Codes, modifiers and actions have the same numbers in
// both packages, which a test pins.
func vtKey(k api.Key) vt.Key {
	out := vt.Key{
		Code: vt.KeyCode(k.Code), Rune: k.Rune, Mods: vt.Mods(k.Mods), Action: vt.KeyAction(k.Action),
		Repeat: k.Repeat, Text: k.Text, Shifted: k.Shifted, Composing: k.Composing, FromBytes: k.FromBytes,
	}
	if w := k.Win32; w != nil {
		out.Win32 = &vt.Win32Record{
			VirtualKey: w.VirtualKey, ScanCode: w.ScanCode, Unicode: w.Unicode, ControlState: w.ControlState,
		}
	}
	return out
}

func (c *client) paneKey(p api.PaneKey) (any, error) {
	keys := append([]api.Key{p.Key}, p.More...)
	if len(keys) > maxKeys {
		return nil, invalid("too many keys")
	}
	for _, k := range keys {
		if err := checkKey(k); err != nil {
			return nil, err
		}
	}
	target, err := c.acting(p.Pane)
	if err != nil {
		return nil, err
	}
	var out []byte
	err = target.withEmulator(func(emu *vt.Emulator) error {
		out, err = encodeKeys(emu, keys)
		return err
	})
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return nil, target.input(out)
}

// encodeKeys returns what the program gets for keys, and scrolls for those
// that are the scrollback's.
func encodeKeys(emu *vt.Emulator, keys []api.Key) (out []byte, err error) {
	for _, k := range keys {
		if pageScroll(emu, k) {
			continue
		}
		if !quiet(k) {
			follow(emu)
		}
		b, err := emu.EncodeKey(vtKey(k), inputTarget())
		if err != nil {
			return nil, err
		}
		out = append(out, b...)
	}
	return out, nil
}

// quiet reports a release or a modifier alone, which leaves a scrolled back view
// where it is.
func quiet(k api.Key) bool {
	return k.Action == api.KeyRelease || k.Code >= api.KeyLeftShift && k.Code <= api.KeyRightSuper ||
		k.Code == api.KeyCapsLock || k.Code == api.KeyScrollLock || k.Code == api.KeyNumLock
}

// scrollbackKeys reports whether PageUp and PageDown are for the scrollback,
// as in herdr.
func scrollbackKeys(m vt.Modes) bool {
	// Bracketed paste tells a shell's line editor apart from a pager.
	return !m.Alternate && !m.Mouse && (!m.ApplicationCursor || m.BracketedPaste)
}

// pageScroll scrolls the scrollback for plain PageUp and PageDown when the
// program would not use them, as herdr does. It reports whether the key is
// done with.
func pageScroll(emu *vt.Emulator, k api.Key) bool {
	if k.Code != api.KeyPageUp && k.Code != api.KeyPageDown || k.Mods != 0 {
		return false
	}
	if !scrollbackKeys(emu.Modes()) {
		return false
	}
	if k.Action != api.KeyRelease {
		page := emu.ScrollInfo().Rows
		if k.Code == api.KeyPageUp {
			page = -page
		}
		emu.ScrollBy(page)
	}
	return true
}

func checkMouse(m api.PaneMouse) error {
	switch {
	case m.Action < api.MousePress || m.Action > api.MouseMotion:
		return invalid("mouse action %d", m.Action)
	case m.Button < api.ButtonNone || m.Button > api.WheelRight:
		return invalid("mouse button %d", m.Button)
	case m.Mods >= api.ModMeta<<1:
		return invalid("modifiers %#x", m.Mods)
	}
	return checkCell(m.Col, m.Row)
}

func checkCell(col, row int) error {
	if col < 0 || row < 0 || col >= proto.MaxDim || row >= proto.MaxDim {
		return invalid("cell %d,%d", col, row)
	}
	return nil
}

// hover is motion without a button: it neither takes over the tab nor moves
// the view.
func hover(m api.PaneMouse) bool {
	return m.Action == api.MouseMotion && m.Button == api.ButtonNone
}

func (c *client) paneMouse(p api.PaneMouse) (any, error) {
	if err := checkMouse(p); err != nil {
		return nil, err
	}
	target, err := c.mouseTarget(p)
	if err != nil {
		return nil, err
	}
	var out []byte
	route := api.MouseToClient
	err = target.withEmulator(func(emu *vt.Emulator) error {
		out, route, err = routeMouse(emu, p, c.s.scrollLines())
		return err
	})
	if err == nil && len(out) > 0 {
		err = target.input(out)
	}
	return api.MouseResult{Route: route}, err
}

func (c *client) mouseTarget(p api.PaneMouse) (*pane, error) {
	if !hover(p) {
		return c.acting(p.Pane)
	}
	return c.find(p.Pane)
}

// routeMouse decides what a mouse event does and returns the bytes for the
// program.
func routeMouse(emu *vt.Emulator, p api.PaneMouse, scrollLines int) ([]byte, string, error) {
	// Actions, buttons and modifiers have the same numbers in both packages.
	m := vt.Mouse{
		Action: vt.MouseAction(p.Action), Button: vt.MouseButton(p.Button), Mods: vt.Mods(p.Mods),
		Col: uint16(p.Col), Row: uint16(p.Row), Lines: scrollLines,
	}
	if o := p.Offset; o != nil { // vt keeps it within the cell
		m.Offset = vt.CellOffset{X: o.X, Y: o.Y, Width: o.Cell.Width, Height: o.Cell.Height}
	}
	if p.Button >= api.WheelUp {
		return routeWheel(emu, m)
	}
	if !emu.Modes().Mouse {
		return nil, api.MouseToClient, nil
	}
	out, err := emu.EncodeMouse(m)
	if len(out) > 0 && !hover(p) {
		follow(emu)
	}
	return out, api.MouseToProgram, err
}

func routeWheel(emu *vt.Emulator, m vt.Mouse) ([]byte, string, error) {
	res, err := emu.Wheel(m, inputTarget())
	switch {
	case err != nil:
		return nil, api.MouseToClient, err
	case res.Route != vt.WheelScrollback:
		follow(emu)
		return res.Bytes, api.MouseToProgram, nil
	case res.Lines == 0:
		return nil, api.MouseToClient, nil
	}
	emu.ScrollBy(-res.Lines)
	return nil, api.MouseScrolled, nil
}

func (c *client) panePaste(p api.PanePaste) (any, error) {
	if len(p.Text) > maxPaste {
		return nil, proto.ErrFrameTooLarge
	}
	if p.NeedPrompt { // before acting on it: a refusal leaves the pane as it is
		target, err := c.find(p.Pane)
		if err == nil {
			err = target.atPrompt()
		}
		if err != nil {
			return nil, err
		}
	}
	target, err := c.acting(p.Pane)
	if err != nil {
		return nil, err
	}
	if p.Path {
		return nil, target.pastePath(p.Text, p.NeedBracketed)
	}
	return nil, target.paste(p.Text, p.NeedBracketed)
}

// atPrompt is why the shell of the pane does not wait for a command, nil if it
// does. It looks now: what clients were told may be behind.
func (p *pane) atPrompt() error {
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	info, _ := p.about()
	if term != nil && info.Agent == "" {
		// The whole job: what a shell runs can be in its own process group.
		if job, err := term.ForegroundJob(); err == nil && p.s.opts.Agents.Look(job...).Prompt {
			return nil
		}
	}
	return invalid("no shell waits for a command in the terminal")
}

func (p *pane) pastePath(path string, needBracketed bool) error {
	text, err := p.asArgument(path)
	if err != nil {
		return err
	}
	return p.paste(text, needBracketed)
}

// paste gives the program text. needBracketed refuses line breaks that it would
// take for Enter.
func (p *pane) paste(text string, needBracketed bool) error {
	var out []byte
	err := p.withEmulator(func(emu *vt.Emulator) (err error) {
		if needBracketed && !emu.Modes().BracketedPaste && strings.ContainsFunc(text, unicode.IsControl) {
			return invalid("the program takes no bracketed pastes, so a text with line breaks is not inserted")
		}
		follow(emu)
		out, err = emu.EncodePaste(text, inputTarget())
		return err
	})
	if err != nil {
		return err
	}
	return p.input(out)
}

func (c *client) clientFocus(p api.ClientFocus) (any, error) {
	return nil, c.s.update(launch{}, func() error {
		if !c.attached {
			return errNotAttached
		}
		c.blurred = !p.Focused
		if p.Focused && c.inFront() {
			c.s.active = c
			c.s.look(true)
		}
		c.s.sync(launch{}) // no event says that focus changed
		return nil
	})
}

// find returns a pane without acting on it.
func (c *client) find(id state.ID) (*pane, error) {
	if p := c.s.pane(id); p != nil {
		return p, nil
	}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if c.popup != nil && c.popup.id == id {
		return c.popup, nil
	}
	return nil, c.s.noPane(id)
}
