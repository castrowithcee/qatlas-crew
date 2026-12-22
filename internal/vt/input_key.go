// The keyboard rules in this file (the table for programs that negotiated no
// keyboard protocol, the text and modifier handling and the ConPTY records)
// are adapted from herdr (src/pane/input.rs, src/pane/terminal.rs and
// src/platform/windows.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package vt

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.mitchellh.com/libghostty"
)

// Target is the kind of pseudoterminal that input is encoded for.
type Target int

// Targets.
const (
	TargetUnix Target = iota
	TargetConPTY
)

// Mods is a set of modifier keys.
type Mods uint8

// Modifiers. A key with Hyper or Meta is never sent.
const (
	ModShift Mods = 1 << iota
	ModCtrl
	ModAlt
	ModSuper
	ModHyper
	ModMeta
)

// KeyAction says whether a key went down, repeats or was let go.
type KeyAction int

// Key actions.
const (
	KeyPress KeyAction = iota
	KeyRepeat
	KeyRelease
)

// Win32Record is a key record as a Windows console reports it.
type Win32Record struct {
	VirtualKey, ScanCode, Unicode uint16
	ControlState                  uint32
}

// Key is one keyboard event.
type Key struct {
	// Code names the key. For KeyRune, Rune holds the character.
	Code   KeyCode
	Rune   rune
	Mods   Mods
	Action KeyAction
	// Repeat is the number of grouped presses, 0 counts as 1.
	Repeat uint16
	// Text is what the key typed on the user's layout, if the host said so.
	Text string
	// Shifted is the character of the key with Shift, if the host said so.
	Shifted rune
	// Composing marks a dead key.
	Composing bool
	// Win32 is the record of a Windows host.
	Win32 *Win32Record
	// FromBytes marks a key read from terminal input bytes.
	FromBytes bool
}

// EncodeKey returns the bytes that send k to the program, according to the
// keyboard modes it has set. It returns nil if the program gets nothing.
func (e *Emulator) EncodeKey(k Key, t Target) ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.encodeKey(k, t)
}

func (e *Emulator) encodeKey(k Key, t Target) ([]byte, error) {
	if k.Mods&(ModHyper|ModMeta) != 0 {
		return nil, nil
	}
	flags, err := e.term.KittyKeyboardFlags()
	if err != nil {
		return nil, err
	}
	modifyOther, err := e.term.ModifyOtherKeysState2()
	if err != nil {
		return nil, err
	}
	legacy := flags == 0 && !modifyOther
	if legacy {
		// Legacy encoding has no Super: Cmd+C would type "c".
		if k.Mods&ModSuper != 0 {
			return nil, nil
		}
		if t == TargetConPTY {
			if record := conPTYRecord(k); record != nil {
				return record, nil
			}
		}
	}
	return e.encodeGhostty(k, legacy)
}

func (e *Emulator) encodeGhostty(k Key, legacy bool) ([]byte, error) {
	enc, err := libghostty.NewKeyEncoder()
	if err != nil {
		return nil, err
	}
	defer enc.Close()
	if err := enc.SetFromTerminal(e.term); err != nil {
		return nil, err
	}
	// Alt is already decoded from the host, macOS Option keeps that meaning.
	if err := enc.SetOptionAsAlt(libghostty.OptionAsAltTrue); err != nil {
		return nil, err
	}
	if legacy {
		k = legacyShellKey(k)
	}
	out, err := encodeEvent(enc, k, legacy)
	if err != nil || k.Repeat <= 1 || k.Action == KeyRelease {
		return out, err
	}
	k.Action = KeyRepeat
	repeated, err := encodeEvent(enc, k, legacy)
	if err != nil {
		return nil, err
	}
	return append(out, bytes.Repeat(repeated, int(k.Repeat)-1)...), nil
}

// legacyShellKey keeps the classic key for chords that libghostty would send
// as escape sequences plain shells cannot read.
func legacyShellKey(k Key) Key {
	chord := k.Mods &^ ModAlt
	classic := func(code KeyCode) Key {
		return Key{Code: code, Mods: k.Mods & ModAlt, Action: k.Action, Repeat: k.Repeat}
	}
	isRune := func(r rune) bool { return k.Code == KeyRune && k.Rune == r && chord == ModCtrl }
	switch {
	case k.Code == KeyEnter && chord != 0, isRune('m'):
		return classic(KeyEnter)
	case isRune('i'), k.Code == KeyTab && chord == ModCtrl:
		return classic(KeyTab)
	case isRune('['):
		return classic(KeyEscape)
	case k.Code == KeyRune && chord&^ModShift == ModCtrl && isASCIILetter(k.Rune) &&
		(chord&ModShift != 0 || unicode.IsUpper(k.Rune)):
		// Ctrl+Shift+letter is the plain control byte everywhere. Ctrl+I and
		// Ctrl+M then follow the rows above.
		return legacyShellKey(Key{
			Rune: unicode.ToLower(k.Rune), Mods: ModCtrl | k.Mods&ModAlt,
			Action: k.Action, Repeat: k.Repeat,
		})
	}
	return k
}

func isASCIILetter(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }

func encodeEvent(enc *libghostty.KeyEncoder, k Key, legacy bool) ([]byte, error) {
	ev, err := libghostty.NewKeyEvent()
	if err != nil {
		return nil, err
	}
	defer ev.Close()
	mods := ghosttyMods(k.Mods)
	switch k.Code {
	case KeyRune:
		mods, err = setRune(ev, k, mods, legacy)
	case KeyBackTab:
		mods |= libghostty.ModShift
		err = ev.SetKey(libghostty.KeyTab)
	default:
		key, ok := ghosttyKeys[k.Code]
		if !ok {
			return nil, nil
		}
		err = ev.SetKey(key)
	}
	if err != nil {
		return nil, err
	}
	actions := map[KeyAction]libghostty.KeyAction{
		KeyPress: libghostty.KeyActionPress, KeyRepeat: libghostty.KeyActionRepeat,
		KeyRelease: libghostty.KeyActionRelease,
	}
	if err := ev.SetAction(actions[k.Action]); err != nil {
		return nil, err
	}
	if err := ev.SetMods(mods); err != nil {
		return nil, err
	}
	if err := ev.SetComposing(k.Composing); err != nil {
		return nil, err
	}
	return enc.Encode(ev)
}

// setRune describes a character key and returns the modifiers including a
// Shift that only the character itself showed.
func setRune(ev *libghostty.KeyEvent, k Key, mods libghostty.Mods, legacy bool) (libghostty.Mods, error) {
	// An uppercase letter's key is its lowercase letter on every layout.
	// Nothing else is inferred: punctuation does not say which key made it.
	base := k.Rune
	if unicode.IsUpper(base) {
		base = unicode.ToLower(base)
	}
	if base != k.Rune {
		mods |= libghostty.ModShift
	}
	key, ok := ghosttyRuneKeys[base]
	if !ok {
		key = libghostty.KeyUnidentified
	}
	if err := ev.SetKey(key); err != nil {
		return mods, err
	}
	shifted := mods&libghostty.ModShift != 0
	text := keyText(k, base, shifted)
	if text == "" {
		return mods, ev.SetUnshiftedCodepoint(base)
	}
	if shifted && shiftMadeText(k, base, text) {
		if err := ev.SetConsumedMods(libghostty.ModShift); err != nil {
			return mods, err
		}
	}
	if err := ev.SetUnshiftedCodepoint(unshiftedCodepoint(k, base, text, legacy)); err != nil {
		return mods, err
	}
	return mods, ev.SetUTF8(text)
}

// shiftMadeText reports whether text already includes the held Shift: it
// differs from the key, the host reported it, or it is a non-letter given
// without a shifted character.
func shiftMadeText(k Key, base rune, text string) bool {
	if !strings.HasPrefix(text, string(base)) {
		return true
	}
	return text != " " && (k.Text != "" || k.Shifted == 0 && !unicode.IsLetter(base))
}

// unshiftedCodepoint is the key's own character. For Alt with non-ASCII text
// it is the text: libghostty on macOS would put the unshifted character after
// the Alt prefix instead of the key's real output.
func unshiftedCodepoint(k Key, base rune, text string, legacy bool) rune {
	first, size := utf8.DecodeRuneInString(text)
	if legacy && k.Mods&ModAlt != 0 && k.Mods&ModCtrl == 0 && size == len(text) && first > unicode.MaxASCII {
		return first
	}
	return base
}

// keyText is what the key produced on the user's layout, before Ctrl and Alt.
func keyText(k Key, base rune, shifted bool) string {
	if k.Text != "" && !containsControl(k.Text) {
		return k.Text
	}
	produced := base
	switch {
	case shifted && k.Shifted != 0:
		produced = k.Shifted
	case shifted && unicode.IsLower(base):
		produced = unicode.ToUpper(base)
	}
	if unicode.IsControl(produced) {
		return ""
	}
	return string(produced)
}

func containsControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// conPTYRecord is the Win32 input mode record for a program that negotiated no
// keyboard protocol, or nil if the key has none. A Windows host's record is
// passed on, Escape and Shift+Enter are built.
func conPTYRecord(k Key) []byte {
	var r Win32Record
	switch {
	case k.Win32 != nil:
		r = *k.Win32
	case k.Code == KeyEscape && k.Mods == 0 && k.Action == KeyPress && !k.FromBytes:
		return []byte("\x1b[27;1;27;1;0;1_\x1b[27;1;27;0;0;1_")
	case k.Code == KeyEnter && k.Mods == ModShift:
		r = Win32Record{VirtualKey: 13, ScanCode: 28, Unicode: 13, ControlState: 16}
	default:
		return nil
	}
	down, repeat := 1, max(k.Repeat, 1)
	if k.Action == KeyRelease {
		down, repeat = 0, 1
	}
	return fmt.Appendf(nil, "\x1b[%d;%d;%d;%d;%d;%d_",
		r.VirtualKey, r.ScanCode, r.Unicode, down, r.ControlState, repeat)
}
