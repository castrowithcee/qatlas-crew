// Telling keys from terminal sequences in the records of a Windows console
// follows herdr (src/client/input/windows_vti.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	focusGained, focusLost, sizeHead = "\x1b[I", "\x1b[O", "\x1b[8;"
	pasteStart, pasteEnd             = "\x1b[200~", "\x1b[201~"
	kittyEscape, kittyShift          = "\x1b[27u", "\x1b[%d;2u"
)

// consoleInput turns the input records of a Windows console in VT input mode
// into bytes for the key parser of Bubble Tea. Characters of terminal sequences
// pass as they are. A key becomes one sequence that carries its whole record,
// see consoleKey.marker, so that it keeps its place among them.
//
// In Win32 input mode the console writes a key as the characters of ESC [ Vk ;
// Sc ; Uc ; Kd ; Cs ; Rc _. A console that does not know the mode sends what the
// key would write in a terminal, and records of the keys that write nothing.
type consoleInput struct {
	out    []byte
	frame  string      // start of what may be a key in Win32 input mode
	escape *consoleKey // not yet known to be the key or the start of a sequence
	high   rune        // first half of a surrogate pair
	tail   string      // the last characters passed on, to find a paste
	paste  bool        // in a bracketed paste, where keys are text
	// base returns what a key types without modifiers, 0 if nothing. It may be
	// nil.
	base func(key, scan uint16) rune
	// open reports whether an answer of the terminal is awaited. It may be nil.
	open func() bool
}

// record takes in a key record as the console reports it.
func (c *consoleInput) record(k consoleKey) {
	if k.key != 0 {
		c.unframe()
		c.key(k)
		return
	}
	if !k.down {
		return
	}
	repeat := max(k.repeat, 1)
	k.repeat = 1
	for range repeat {
		if !c.framed(k) {
			c.unframe()
			if k.char != '\x1b' {
				c.key(k)
				continue
			}
			c.frame = "\x1b"
		}
	}
}

// framed reports whether the character continues a key in Win32 input mode, and
// takes in the key if it is the last one.
func (c *consoleInput) framed(k consoleKey) bool {
	next := c.frame + string(rune(k.char))
	switch digit := k.char >= '0' && k.char <= '9' || k.char == ';'; {
	case next == "\x1b" || next == "\x1b[" || digit && strings.HasPrefix(next, "\x1b["):
		c.frame = next
		return true
	case k.char == '_' && c.frame != "":
		var inner consoleKey
		var down int
		if n, _ := fmt.Sscanf(next, "\x1b[%d;%d;%d;%d;%d;%d_",
			&inner.key, &inner.scan, &inner.char, &down, &inner.state, &inner.repeat); n < 6 {
			return false
		}
		inner.down = down != 0
		c.frame = ""
		c.key(inner)
		return true
	}
	return false
}

// unframe passes on characters that turned out to be no key.
func (c *consoleInput) unframe() {
	frame := c.frame
	c.frame = ""
	for _, r := range frame {
		c.char(uint16(r))
	}
}

func (c *consoleInput) key(k consoleKey) {
	repeat := max(k.repeat, 1)
	switch composed := k.composed(); {
	case c.paste || k.text():
		if k.down || composed {
			for range repeat {
				c.typed(k)
			}
		}
		return
	case composed:
		c.flushEscape()
		c.char(k.char)
		k.char = 0
	}
	c.flushEscape()
	if k.down && repeat == 1 && k.escapes() {
		c.escape = &k
		return
	}
	c.event(k)
}

// typed passes on the character of a record that is no key.
func (c *consoleInput) typed(k consoleKey) {
	switch {
	case k.key == vkEscape:
		k.char = '\x1b'
	case k.char == 0 && (c.paste || k.key == vkPacket || k.key == vkProcess):
		return
	case !c.paste && k.state&stateShift != 0 && (k.char == '\r' || k.char == '\t'):
		c.flushEscape()
		c.out = fmt.Appendf(c.out, kittyShift, k.char) // the character does not show the Shift
		return
	}
	c.char(k.char)
}

// char passes on a UTF-16 character of a sequence or of text.
func (c *consoleInput) char(unit uint16) {
	r := rune(unit)
	switch {
	case c.high != 0:
		r = utf16.DecodeRune(c.high, r)
		c.high = 0
	case utf16.IsSurrogate(r):
		c.high = r
		return
	}
	if !c.paste {
		// Some hosts report the Escape of a mouse sequence like the key.
		if c.escape != nil && (r == '\x1b' || c.escape.key != 0 && r != '[') {
			c.flushEscape()
		}
		if r == '\x1b' {
			c.escape = &consoleKey{}
			return
		}
		if c.escape != nil {
			c.escape = nil
			c.pass('\x1b')
		}
	}
	c.pass(r)
}

func (c *consoleInput) pass(r rune) {
	c.out = append(c.out, string(r)...)
	c.tail += string(r)
	c.tail = c.tail[max(len(c.tail)-len(pasteStart), 0):]
	switch c.tail {
	case pasteStart:
		c.paste = true
	case pasteEnd:
		c.paste = false
	}
}

func (c *consoleInput) event(k consoleKey) {
	if c.base != nil && k.char == 0 && k.symbol() {
		k.base = c.base(k.key, k.scan)
	}
	c.tail = ""
	c.out = append(c.out, k.marker()...)
}

// flushEscape passes on an Escape that starts no sequence. It is not the plain
// character: the parser would take what follows for a key with Alt. While an
// answer is awaited it may be the start of one, which answerHold decides.
func (c *consoleInput) flushEscape() {
	k := c.escape
	c.escape = nil
	switch {
	case k == nil:
	case k.key != 0:
		c.event(*k)
	case c.open != nil && c.open():
		c.out = append(c.out, '\x1b')
	default:
		c.out = append(c.out, kittyEscape...)
	}
}

// waiting reports whether the next record decides what came before.
func (c *consoleInput) waiting() bool { return c.frame != "" || c.escape != nil }

// flush says that nothing follows what is waiting.
func (c *consoleInput) flush() {
	c.unframe()
	c.flushEscape()
}

func (c *consoleInput) focus(gained bool) {
	c.flush()
	if gained {
		c.out = append(c.out, focusGained...)
	} else {
		c.out = append(c.out, focusLost...)
	}
}

func (c *consoleInput) resize(cols, rows int) {
	c.flush()
	c.out = append(c.out, sizeHead+strconv.Itoa(rows)+";"+strconv.Itoa(cols)+"t"...)
}
