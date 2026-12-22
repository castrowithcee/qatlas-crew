package ui

import (
	"strconv"
	"unicode/utf16"
)

// Keys and states of the Windows console API.
const (
	vkShift, vkControl, vkMenu       = 0x10, 0x11, 0x12
	vkCapital                        = 0x14
	vkLeftWin, vkRightWin            = 0x5b, 0x5c
	vkNumLock, vkScroll              = 0x90, 0x91
	stateRightCtrl, stateLeftCtrl    = 0x4, 0x8
	focusGained, focusLost, sizeHead = "\x1b[I", "\x1b[O", "\x1b[8;"
)

// consoleKey is a pressed key as the Windows console reports it.
type consoleKey struct {
	key   uint16 // 0 for a character of an escape sequence
	char  uint16 // UTF-16, 0 for a key without a character
	state uint32
}

// consoleInput turns the input records of a Windows console in VT input mode
// into the bytes a terminal sends.
type consoleInput struct {
	high rune // first half of a surrogate pair
	out  []byte
}

func (c *consoleInput) press(k consoleKey) {
	if k.silent() {
		return
	}
	r := rune(k.char)
	switch {
	case c.high != 0:
		r = utf16.DecodeRune(c.high, r)
		c.high = 0
	case utf16.IsSurrogate(r):
		c.high = r
		return
	}
	c.out = append(c.out, string(r)...)
}

// silent reports whether the key sends nothing. The console passes on keys it
// has no sequence for, such as Shift alone, with the character 0. That is also
// the character of Ctrl+Space, which arrives without a key or with Ctrl held.
func (k consoleKey) silent() bool {
	if k.char != 0 || k.key == 0 {
		return false
	}
	switch k.key {
	case vkShift, vkControl, vkMenu, vkCapital, vkLeftWin, vkRightWin, vkNumLock, vkScroll:
		return true
	}
	return k.state&(stateLeftCtrl|stateRightCtrl) == 0
}

func (c *consoleInput) focus(gained bool) {
	if gained {
		c.out = append(c.out, focusGained...)
	} else {
		c.out = append(c.out, focusLost...)
	}
}

func (c *consoleInput) resize(cols, rows int) {
	c.out = append(c.out, sizeHead+strconv.Itoa(rows)+";"+strconv.Itoa(cols)+"t"...)
}
