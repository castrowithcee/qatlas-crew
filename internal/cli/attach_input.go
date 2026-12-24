// The keys of "terminal attach" follow herdr (src/client/attach.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package cli

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	attachPrefix = 0x02 // ctrl+b
	// maxAttachPaste is what a paste may hold before it is sent in pieces.
	maxAttachPaste = 1 << 20
)

var (
	pasteOpen  = []byte("\x1b[200~")
	pasteClose = []byte("\x1b[201~")
	mouseOpen  = []byte("\x1b[<")
	pageUp     = []byte("\x1b[5~")
	pageDown   = []byte("\x1b[6~")
)

// attachStep is one thing to do with typed input. Without method it detaches.
type attachStep struct {
	method string
	params any
}

// attachInput splits what the terminal of "terminal attach" reads. The wheel
// and the page keys scroll, mouse reports go by the mode of the program,
// ctrl+b q detaches and ctrl+b ctrl+b types ctrl+b. All else is passed on as
// it is.
type attachInput struct {
	prefix bool
	held   []byte // the start of a paste or a mouse report
}

// feed returns the steps for data on a terminal of rows lines.
func (a *attachInput) feed(data []byte, rows int) []attachStep {
	data = append(a.held, data...)
	a.held = nil
	var out attachSteps
	for len(data) > 0 {
		if n, escape := a.escape(&out, data, rows); escape {
			if n == 0 {
				a.held = data
				break
			}
			data = data[n:]
			continue
		}
		if a.key(&out, data[0]) {
			return append(out.done(), attachStep{})
		}
		data = data[1:]
	}
	return out.done()
}

// attachSteps collects the steps, with the typed bytes between them in one.
type attachSteps struct {
	steps []attachStep
	plain []byte
}

func (s *attachSteps) done() []attachStep {
	if len(s.plain) > 0 {
		s.steps = append(s.steps, forward(s.plain))
		s.plain = nil
	}
	return s.steps
}

// special adds a step after what was typed before it, the prefix included.
func (a *attachInput) special(out *attachSteps, step attachStep) {
	if a.prefix {
		a.prefix = false
		out.plain = append(out.plain, attachPrefix)
	}
	out.done()
	out.steps = append(out.steps, step)
}

// key takes a typed byte and reports whether it detaches.
func (a *attachInput) key(out *attachSteps, b byte) bool {
	switch {
	case a.prefix && b == 'q':
		return true
	case a.prefix:
		a.prefix = false
		if b != attachPrefix {
			out.plain = append(out.plain, attachPrefix)
		}
		out.plain = append(out.plain, b)
	case b == attachPrefix:
		a.prefix = true
	default:
		out.plain = append(out.plain, b)
	}
	return false
}

// escape takes a paste, a mouse report or a page key at the start of data and
// returns its length, 0 if more bytes are needed. It reports false for
// anything else.
func (a *attachInput) escape(out *attachSteps, data []byte, rows int) (int, bool) {
	switch {
	case bytes.HasPrefix(data, pasteOpen):
		n := bytes.Index(data, pasteClose)
		switch {
		case n >= 0:
			n += len(pasteClose)
		case len(data) < maxAttachPaste:
			return 0, true
		default:
			n = len(data)
		}
		a.special(out, forward(data[:n]))
		return n, true
	case bytes.HasPrefix(data, mouseOpen):
		step, n := mouseStep(data)
		if step.method != "" {
			a.special(out, step)
		}
		return n, true
	case bytes.HasPrefix(data, pageUp) || bytes.HasPrefix(data, pageDown):
		direction := api.Up
		if bytes.HasPrefix(data, pageDown) {
			direction = api.Down
		}
		a.special(out, attachStep{api.MethodTerminalScroll, api.TerminalScroll{
			Direction: direction, Lines: max(rows-1, 1), Source: api.ScrollPageKey,
		}})
		return len(pageUp), true
	}
	return 0, false
}

func forward(data []byte) attachStep {
	return attachStep{api.MethodTerminalInput, api.TerminalInput{Data: bytes.Clone(data)}}
}

// mouseStep reads an SGR mouse report and returns its length, 0 if more bytes
// are needed. A report of no use has no method.
func mouseStep(data []byte) (attachStep, int) {
	end := len(mouseOpen)
	for end < len(data) && (data[end] == ';' || data[end] >= '0' && data[end] <= '9') && end < 32 {
		end++
	}
	if end == len(data) {
		return attachStep{}, 0
	}
	parts := strings.Split(string(data[len(mouseOpen):end]), ";")
	if last := data[end]; (last != 'M' && last != 'm') || len(parts) != 3 {
		return attachStep{}, end
	}
	var v [3]int
	for i, p := range parts {
		v[i], _ = strconv.Atoi(p)
	}
	return reportStep(v[0], v[1]-1, v[2]-1, data[end] == 'm'), end + 1
}

// reportStep turns the button bits of a mouse report into a request.
func reportStep(bits, col, row int, released bool) attachStep {
	if col < 0 || row < 0 {
		return attachStep{}
	}
	var mods api.Mods
	for bit, mod := range map[int]api.Mods{4: api.ModShift, 8: api.ModAlt, 16: api.ModCtrl} {
		if bits&bit != 0 {
			mods |= mod
		}
	}
	if bits&64 != 0 {
		direction, ok := map[int]string{0: api.Up, 1: api.Down}[bits&3]
		if !ok {
			return attachStep{} // sideways
		}
		return attachStep{api.MethodTerminalScroll, api.TerminalScroll{
			Direction: direction, Lines: vt.WheelScrollLines, Col: col, Row: row, Mods: mods,
		}}
	}
	m := api.TerminalMouse{Col: col, Row: row, Mods: mods, Action: api.MousePress}
	m.Button = [4]api.MouseButton{api.ButtonLeft, api.ButtonMiddle, api.ButtonRight, api.ButtonNone}[bits&3]
	switch {
	case bits&32 != 0:
		m.Action = api.MouseMotion
	case released:
		m.Action = api.MouseRelease
	}
	return attachStep{api.MethodTerminalMouse, m}
}
