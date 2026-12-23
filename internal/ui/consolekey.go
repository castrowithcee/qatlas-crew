// What a key record of a Windows console means follows herdr
// (src/client/input/windows_vti.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Keys and states of the Windows console API.
const (
	vkShift, vkControl, vkMenu    = 0x10, 0x11, 0x12
	vkEscape, vkSpace             = 0x1b, 0x20
	vkNumpad0, vkNumpad9          = 0x60, 0x69
	vkF1, vkF24                   = 0x70, 0x87
	vkProcess, vkPacket           = 0xe5, 0xe7 // of an input method, and text without a key
	scanRightShift                = 0x36
	stateRightAlt, stateLeftAlt   = 0x1, 0x2
	stateRightCtrl, stateLeftCtrl = 0x4, 0x8
	stateShift, stateEnhanced     = 0x10, 0x100
	stateCtrl                     = stateLeftCtrl | stateRightCtrl
	stateAlt                      = stateLeftAlt | stateRightAlt
	stateAltGr                    = stateLeftCtrl | stateRightAlt
)

var namedKeys = map[uint16]rune{
	0x08: tea.KeyBackspace, 0x09: tea.KeyTab, 0x0c: tea.KeyBegin, 0x0d: tea.KeyEnter, vkEscape: tea.KeyEscape,
	vkShift: tea.KeyLeftShift, vkControl: tea.KeyLeftCtrl, vkMenu: tea.KeyLeftAlt,
	0xa0: tea.KeyLeftShift, 0xa1: tea.KeyRightShift, 0xa2: tea.KeyLeftCtrl, 0xa3: tea.KeyRightCtrl,
	0xa4: tea.KeyLeftAlt, 0xa5: tea.KeyRightAlt, 0x5b: tea.KeyLeftSuper, 0x5c: tea.KeyRightSuper,
	0x13: tea.KeyPause, 0x14: tea.KeyCapsLock, 0x90: tea.KeyNumLock, 0x91: tea.KeyScrollLock,
	0x21: tea.KeyPgUp, 0x22: tea.KeyPgDown, 0x23: tea.KeyEnd, 0x24: tea.KeyHome,
	0x25: tea.KeyLeft, 0x26: tea.KeyUp, 0x27: tea.KeyRight, 0x28: tea.KeyDown,
	0x2c: tea.KeyPrintScreen, 0x2d: tea.KeyInsert, 0x2e: tea.KeyDelete, 0x5d: tea.KeyMenu,
	0xad: tea.KeyMute, 0xae: tea.KeyLowerVol, 0xaf: tea.KeyRaiseVol, 0xb0: tea.KeyMediaNext,
	0xb1: tea.KeyMediaPrev, 0xb2: tea.KeyMediaStop, 0xb3: tea.KeyMediaPlayPause,
}

// modifierStates is what a record of a modifier says while it is held.
var modifierStates = map[rune]uint32{
	tea.KeyLeftShift: stateShift, tea.KeyRightShift: stateShift, tea.KeyLeftCtrl: stateLeftCtrl,
	tea.KeyRightCtrl: stateRightCtrl, tea.KeyLeftAlt: stateLeftAlt, tea.KeyRightAlt: stateRightAlt,
}

// consoleKey is a key record of a Windows console.
type consoleKey struct {
	key    uint16 // 0 for a character of a sequence
	scan   uint16
	char   uint16 // UTF-16, 0 for a key without a character
	down   bool
	state  uint32
	repeat uint16 // 0 counts as 1
	base   rune   // what a symbol key types without modifiers, if char does not say
}

// marker is the sequence that takes a record through the key parser of Bubble
// Tea: a report of the terminal's version, which passes unchanged and at once.
const marker = "\x1bP>|qcrew-key;%d;%d;%d;%t;%d;%d;%d\x9c"

func (k consoleKey) marker() string {
	return fmt.Sprintf(marker, k.key, k.scan, k.char, k.down, k.state, k.repeat, k.base)
}

// consoleFilter turns the reports made by marker back into records, before
// Bubble Tea takes them for the terminal's name.
func consoleFilter(_ tea.Model, msg tea.Msg) tea.Msg {
	version, ok := msg.(tea.TerminalVersionMsg)
	if !ok {
		return msg
	}
	var k consoleKey
	format := strings.TrimSuffix(strings.TrimPrefix(marker, "\x1bP>|"), "\x9c")
	if _, err := fmt.Sscanf(version.Name, format,
		&k.key, &k.scan, &k.char, &k.down, &k.state, &k.repeat, &k.base); err != nil {
		return msg
	}
	return k
}

// composed reports text entered by its number while Alt was held, which comes
// with the release of Alt.
func (k consoleKey) composed() bool { return k.key == vkMenu && !k.down && k.char != 0 }

// text reports a record that stands for a character, not for a key: of an input
// method, or made up by the console for a character of a sequence. Those have no
// scan code.
func (k consoleKey) text() bool {
	switch {
	case k.key == 0 || k.key == vkPacket || k.key == vkProcess || utf16.IsSurrogate(rune(k.char)):
		return true
	case k.scan != 0 || k.composed():
		return false
	case k.char >= ' ' || k.char == '\x1b' || k.key == vkEscape:
		return k.state&(stateShift|stateCtrl|stateAlt) == 0
	}
	// Ctrl+Space, for whatever key the console takes that.
	return k.char == 0 && k.code() == 0 && k.state&stateCtrl != 0
}

// escapes reports Escape and Ctrl+[, which is the same in a terminal.
func (k consoleKey) escapes() bool {
	return k.char == '\x1b' && k.state&(stateShift|stateAlt) == 0 ||
		k.key == vkEscape && k.state&(stateShift|stateAlt|stateCtrl) == 0
}

// symbol reports keys whose character depends on the layout alone.
func (k consoleKey) symbol() bool {
	return k.key >= 0xba && k.key <= 0xc0 || k.key >= 0xdb && k.key <= 0xdf || k.key == 0xe2
}

func (k consoleKey) letter() bool { return k.key >= 'A' && k.key <= 'Z' }
func (k consoleKey) digit() bool  { return k.key >= '0' && k.key <= '9' }

// printable reports a key with a character that is not a control character.
func (k consoleKey) printable() bool { return !unicode.IsControl(rune(k.char)) }

// code is the code of a key that has a name, else 0.
func (k consoleKey) code() rune {
	enhanced := k.state&stateEnhanced != 0
	switch {
	case k.key >= vkF1 && k.key <= vkF24:
		return tea.KeyF1 + rune(k.key-vkF1)
	case k.key == vkShift && k.scan == scanRightShift:
		return tea.KeyRightShift
	case k.key == vkControl && enhanced:
		return tea.KeyRightCtrl
	case k.key == vkMenu && enhanced:
		return tea.KeyRightAlt
	}
	return namedKeys[k.key]
}

// mods are the modifiers of the key. Windows reports AltGr as the left Ctrl and
// the right Alt: on a key that types it is neither.
func (k consoleKey) mods() (m tea.KeyMod) {
	ctrl, alt := k.state&stateCtrl != 0, k.state&stateAlt != 0
	switch altGr := k.state&stateAltGr == stateAltGr; {
	case !ctrl || !alt:
	case altGr && (k.printable() || k.letter() || k.digit() || k.symbol()),
		k.printable() && k.char != ' ': // any Ctrl and Alt type what AltGr does
		ctrl, alt = false, false
	}
	if k.state&stateShift != 0 {
		m |= tea.ModShift
	}
	if ctrl {
		m |= tea.ModCtrl
	}
	if alt {
		m |= tea.ModAlt
	}
	return m
}

// host describes the pressed key as other terminals do. ok is false for a key
// that has no name.
func (k consoleKey) host() (out hostKey, ok bool) {
	out.record = &api.Win32Key{VirtualKey: k.key, ScanCode: k.scan, Unicode: k.char, ControlState: k.state}
	out.Mod = k.mods()
	chord := out.Mod&^tea.ModShift != 0
	if out.Code = k.code(); out.Code != 0 {
		return out, true
	}
	switch r := rune(k.char); {
	case k.key >= vkNumpad0 && k.key <= vkNumpad9 && out.Mod == tea.ModAlt:
		return out, false // enters a character by its number
	case k.printable():
		out.Code = unicode.ToLower(r)
		switch {
		case !chord:
			out.Text = string(r)
		case out.Code == r && !unicode.IsLetter(r):
			out.Mod &^= tea.ModShift // the character already shows it
		}
		if out.Code != r {
			out.ShiftedCode = r
		}
		return out, true
	case r == '\x1b' && !out.Mod.Contains(tea.ModShift) && !out.Mod.Contains(tea.ModAlt):
		out.Code, out.Mod = tea.KeyEscape, 0
		return out, true
	}
	out.Code = k.unprinted()
	out.dead = !chord
	return out, out.Code != 0
}

// unprinted is the character of a key that types nothing, such as one with Ctrl
// or an accent that waits for its letter, 0 if it is not known.
func (k consoleKey) unprinted() rune {
	switch {
	case k.letter():
		return rune(k.key) + 'a' - 'A'
	case k.digit() || k.key == vkSpace:
		return rune(k.key)
	case k.key >= vkNumpad0 && k.key <= vkNumpad9:
		return rune(k.key) - vkNumpad0 + '0'
	case k.char >= 0x1b && k.char <= 0x1f:
		return rune(`[\]^-`[k.char-0x1b])
	case k.char != 0:
		return rune(k.char)&0x1f + 'a' - 1
	}
	return k.base
}

// physical tells keys apart whatever they type.
type physical struct {
	key, scan uint16
	enhanced  bool
}

// consoleKey takes in a record. A release is that of what the press meant, even
// if another modifier is held by then.
func (m *Model) consoleKey(k consoleKey) {
	id := physical{k.key, k.scan, k.state&stateEnhanced != 0}
	host, ok := k.host()
	if !k.down {
		pressed, known := m.kbd.console[id]
		if !known {
			return // of a key that came as text
		}
		delete(m.kbd.console, id)
		host.Code, host.ShiftedCode, host.Text, host.dead = pressed.Code, pressed.ShiftedCode, "", pressed.dead
		m.keyRelease(host)
		return
	}
	if !ok {
		return
	}
	if m.kbd.console == nil {
		m.kbd.console = map[physical]hostKey{}
	}
	m.kbd.console[id] = host
	for i := range max(k.repeat, 1) {
		host.IsRepeat = i > 0
		m.keyPress(host)
	}
}
