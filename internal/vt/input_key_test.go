// The test cases in this file are adapted from herdr (src/pane/terminal.rs and
// src/platform/windows.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md. Herdr's cases that start
// from host bytes are written here as the key its parser reads from them.

package vt

import (
	"strings"
	"testing"
)

func encodeKey(t *testing.T, e *Emulator, k Key, target Target) string {
	t.Helper()
	out, err := e.EncodeKey(k, target)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func emulatorWith(t *testing.T, output string) *Emulator {
	t.Helper()
	e := newEmulator(t, 80, 24)
	e.Write([]byte(output))
	return e
}

func char(r rune, mods Mods) Key { return Key{Rune: r, Mods: mods} }

func enterKey(m Mods) Key { return Key{Code: KeyEnter, Mods: m} }

var keyCases = []struct {
	name, output string
	key          Key
	want         string
}{
	{"plain char", "", char('a', 0), "a"},
	{"shifted letter", "", char('D', ModShift), "D"},
	{"punctuation", "", char('%', 0), "%"},
	{"layout text", "", Key{Rune: 'ö', Text: "ö"}, "ö"},
	{"ctrl+8", "", char('8', ModCtrl), "\x7f"},
	{"backtab", "", Key{Code: KeyBackTab}, "\x1b[Z"},
	{"shift+backtab", "", Key{Code: KeyBackTab, Mods: ModShift}, "\x1b[Z"},
	{"backtab kitty", "\x1b[>1u", Key{Code: KeyBackTab}, "\x1b[9;2u"},
	{"shift+backtab kitty", "\x1b[>1u", Key{Code: KeyBackTab, Mods: ModShift}, "\x1b[9;2u"},
	{"tab", "", Key{Code: KeyTab}, "\t"},
	{"ctrl+tab", "", Key{Code: KeyTab, Mods: ModCtrl}, "\t"},
	{"ctrl+tab kitty", "\x1b[>3u", Key{Code: KeyTab, Mods: ModCtrl}, "\x1b[9;5u"},
	{"up", "", Key{Code: KeyUp}, "\x1b[A"},
	{"up application mode", "\x1b[?1h", Key{Code: KeyUp}, "\x1bOA"},
	{"shift+enter modifyOtherKeys", "\x1b[>4;2m", enterKey(ModShift), "\x1b[27;2;13~"},
	{"shift+enter modifyOtherKeys 1", "\x1b[>4;1m", enterKey(ModShift), "\r"},
	{"shift+enter kitty", "\x1b[>5u", enterKey(ModShift), "\x1b[13;2u"},
	{"ctrl+shift+enter kitty", "\x1b[>1u", enterKey(ModCtrl | ModShift), "\x1b[13;6u"},
	{"enter kitty events", "\x1b[>3u", enterKey(0), "\r"},
	{"backspace kitty events", "\x1b[>3u", Key{Code: KeyBackspace}, "\x7f"},
	{"enter release kitty events", "\x1b[>3u", Key{Code: KeyEnter, Action: KeyRelease}, ""},
	{"backspace release kitty events", "\x1b[>3u", Key{Code: KeyBackspace, Action: KeyRelease}, ""},
	{"backspace", "", Key{Code: KeyBackspace}, "\x7f"},
	{"backspace release", "", Key{Code: KeyBackspace, Action: KeyRelease}, ""},
	{"ctrl+backspace", "", Key{Code: KeyBackspace, Mods: ModCtrl}, "\x08"},
	{"ctrl+backspace kitty", "\x1b[>1u", Key{Code: KeyBackspace, Mods: ModCtrl}, "\x1b[127;5u"},
	{"alt+f", "", char('f', ModAlt), "\x1bf"},
	{"alt+b", "", char('b', ModAlt), "\x1bb"},
	{"alt+A", "", char('A', ModAlt), "\x1bA"},
	{"alt+period", "", char('.', ModAlt), "\x1b."},
	{"alt+shift+o umlaut", "", char('Ö', ModAlt), "\x1bÖ"},
	{"alt+o umlaut", "", char('ö', ModAlt), "\x1bö"},
	{"alt+backspace kitty", "\x1b[>1u", Key{Code: KeyBackspace, Mods: ModAlt}, "\x1b[127;3u"},
	{"ctrl+alt+f kitty", "\x1b[>5u", char('f', ModCtrl|ModAlt), "\x1b[102;7u"},
	{"ctrl+c kitty", "\x1b[>1u", char('c', ModCtrl), "\x1b[99;5u"},
	{"ctrl+a kitty", "\x1b[>1u", char('a', ModCtrl), "\x1b[97;5u"},
	{"german ctrl+plus kitty", "\x1b[>1u", char('+', ModCtrl), "\x1b[43;5u"},
	{"ctrl+c", "", char('c', ModCtrl), "\x03"},
	{"ctrl+m", "", char('m', ModCtrl), "\r"},
	{"ctrl+i", "", char('i', ModCtrl), "\t"},
	{"ctrl+[", "", char('[', ModCtrl), "\x1b"},
	{"ctrl+shift+a", "", char('a', ModCtrl|ModShift), "\x01"},
	{"ctrl+A", "", char('A', ModCtrl), "\x01"},
	{"ctrl+alt+shift+a", "", char('a', ModCtrl|ModAlt|ModShift), "\x1b\x01"},
	{"ctrl+shift+a kitty", "\x1b[>1u", char('a', ModCtrl|ModShift), "\x1b[97;6u"},
	{"ctrl+A kitty", "\x1b[>1u", char('A', ModCtrl), "\x1b[97;6u"},
	{"ctrl+alt+shift+a kitty", "\x1b[>1u", char('a', ModCtrl|ModAlt|ModShift), "\x1b[97;8u"},
	{"ctrl+space", "", Key{Rune: ' ', Mods: ModCtrl, FromBytes: true}, "\x00"},
	{"super+space", "", char(' ', ModSuper), ""},
	{"super+space kitty", "\x1b[>1u", char(' ', ModSuper), "\x1b[32;9u"},
	{"super+c", "", char('c', ModSuper), ""},
	{"super+c kitty", "\x1b[>1u", char('c', ModSuper), "\x1b[99;9u"},
	{"super+enter kitty", "\x1b[>1u", enterKey(ModSuper), "\x1b[13;9u"},
	{"repeat", "", Key{Rune: 'x', Repeat: 3}, "xxx"},
	{"shifted repeat kitty", "\x1b[>15u", Key{Rune: '/', Mods: ModShift, Text: "/", Repeat: 3},
		"\x1b[47;2u\x1b[47;2:2u\x1b[47;2:2u"},
}

func TestEncodeKey(t *testing.T) {
	for _, c := range keyCases {
		e := emulatorWith(t, c.output)
		for _, target := range []Target{TargetUnix, TargetConPTY} {
			// ConPTY replaces Shift+Enter for unnegotiated programs.
			if target == TargetConPTY && c.name == "shift+enter modifyOtherKeys 1" {
				continue
			}
			if got := encodeKey(t, e, c.key, target); got != c.want {
				t.Errorf("%s (target %d): got %q, want %q", c.name, target, got, c.want)
			}
		}
	}
}

func TestHyperAndMetaAreNeverTyped(t *testing.T) {
	for _, output := range []string{"", "\x1b[>1u", "\x1b[>31u"} {
		e := emulatorWith(t, output)
		for _, k := range []Key{char('a', ModMeta), char('x', ModHyper)} {
			if got := encodeKey(t, e, k, TargetUnix); got != "" {
				t.Errorf("after %q: %+v sent %q", output, k, got)
			}
		}
	}
}

func TestModifiedEnterWithoutProtocol(t *testing.T) {
	e := emulatorWith(t, "")
	for _, mods := range []Mods{
		0, ModShift, ModCtrl, ModSuper, ModAlt,
		ModCtrl | ModShift, ModAlt | ModShift, ModAlt | ModCtrl | ModSuper,
	} {
		want := "\r"
		switch {
		case mods&ModSuper != 0:
			want = ""
		case mods&ModAlt != 0:
			want = "\x1b\r"
		}
		for _, action := range []KeyAction{KeyPress, KeyRepeat} {
			if got := encodeKey(t, e, Key{Code: KeyEnter, Mods: mods, Action: action}, TargetUnix); got != want {
				t.Errorf("mods %d action %d: got %q, want %q", mods, action, got, want)
			}
		}
		grouped := Key{Code: KeyEnter, Mods: mods, Repeat: 3}
		if got := encodeKey(t, e, grouped, TargetUnix); got != strings.Repeat(want, 3) {
			t.Errorf("mods %d grouped: got %q", mods, got)
		}
		if got := encodeKey(t, e, Key{Code: KeyEnter, Mods: mods, Action: KeyRelease}, TargetUnix); got != "" {
			t.Errorf("mods %d release: got %q", mods, got)
		}
	}
}

func TestModifiedEnterFollowsNegotiation(t *testing.T) {
	legacy := [4]string{"\r", "\r", "", "\x1b\r"}
	modeTwo := [4]string{"\x1b[27;2;13~", "\x1b[27;5;13~", "\x1b[27;9;13~", "\x1b[27;3;13~"}
	kitty := [4]string{"\x1b[13;2u", "\x1b[13;5u", "\x1b[13;9u", "\x1b[13;3u"}
	e := emulatorWith(t, "")
	for _, step := range []struct {
		output string
		want   [4]string
	}{
		{"", legacy}, {"\x1b[>4;1m", legacy}, {"\x1b[>4;2m", modeTwo}, {"\x1b[>4n", legacy},
		{"\x1b[>4;2m", modeTwo}, {"\x1b[>4;0m", legacy}, {"\x1b[>5u", kitty}, {"\x1b[<u", legacy},
		{"\x1b[>4;2m\x1b[>1u", kitty}, {"\x1b[<u", modeTwo}, {"\x1b[>4;0m", legacy},
		{"\x1b[>4;1m", legacy}, {"\x1b[>04n", legacy}, {"\x1b[>4;2m", modeTwo},
		{"\x1b[>4", modeTwo}, {"n", legacy},
	} {
		e.Write([]byte(step.output))
		for i, mods := range []Mods{ModShift, ModCtrl, ModSuper, ModAlt} {
			if got := encodeKey(t, e, Key{Code: KeyEnter, Mods: mods}, TargetUnix); got != step.want[i] {
				t.Errorf("mods %d after %q: got %q, want %q", mods, step.output, got, step.want[i])
			}
		}
	}
}

func TestReleaseIsEncodedOnce(t *testing.T) {
	e := emulatorWith(t, "\x1b[>11u")
	release := Key{Code: KeyUp, Action: KeyRelease}
	want := encodeKey(t, e, release, TargetUnix)
	release.Repeat = 3
	if got := encodeKey(t, e, release, TargetUnix); want == "" || got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestEmulatorsDoNotShareModes(t *testing.T) {
	first, second := emulatorWith(t, "\x1b[?1h"), emulatorWith(t, "")
	up := Key{Code: KeyUp}
	if a, b := encodeKey(t, first, up, TargetUnix), encodeKey(t, second, up, TargetUnix); a != "\x1bOA" || b != "\x1b[A" {
		t.Errorf("got %q and %q", a, b)
	}
}

func TestEveryKeyCodeIsMapped(t *testing.T) {
	for code := KeyEnter; code <= KeyF25; code++ {
		if _, ok := ghosttyKeys[code]; !ok && code != KeyBackTab {
			t.Errorf("key code %d has no key", code)
		}
	}
}

func TestEncodeKeyConPTY(t *testing.T) {
	record := &Win32Record{VirtualKey: 0x37, ScanCode: 8, ControlState: 8}
	slash := &Win32Record{VirtualKey: 0x37, ScanCode: 8, Unicode: '/', ControlState: 16}
	shiftEnter := "\x1b[13;28;13;1;16;1_"
	cases := []struct {
		name, output string
		key          Key
		want         string
	}{
		{"host record", "", Key{Rune: '7', Mods: ModCtrl, Repeat: 3, Win32: record}, "\x1b[55;8;0;1;8;3_"},
		{"host record release", "", Key{Rune: '7', Mods: ModCtrl, Action: KeyRelease, Repeat: 3, Win32: record},
			"\x1b[55;8;0;0;8;1_"},
		{"grouped host record", "", Key{Rune: '/', Mods: ModShift, Text: "/", Repeat: 3, Win32: slash},
			"\x1b[55;8;47;1;16;3_"},
		{"escape", "", Key{Code: KeyEscape}, "\x1b[27;1;27;1;0;1_\x1b[27;1;27;0;0;1_"},
		{"escape repeat", "", Key{Code: KeyEscape, Action: KeyRepeat}, "\x1b"},
		{"escape release", "", Key{Code: KeyEscape, Action: KeyRelease}, ""},
		{"escape from bytes", "", Key{Code: KeyEscape, FromBytes: true}, "\x1b"},
		{"alt+escape", "", Key{Code: KeyEscape, Mods: ModAlt}, "\x1b\x1b"},
		{"shift+enter", "", Key{Code: KeyEnter, Mods: ModShift}, shiftEnter},
		{"shift+enter modifyOtherKeys 1", "\x1b[>4;1m", Key{Code: KeyEnter, Mods: ModShift}, shiftEnter},
		{"enter", "", Key{Code: KeyEnter}, "\r"},
		{"ctrl+enter", "", Key{Code: KeyEnter, Mods: ModCtrl}, "\r"},
		{"alt+enter", "", Key{Code: KeyEnter, Mods: ModAlt}, "\x1b\r"},
		{"super+enter", "", Key{Code: KeyEnter, Mods: ModSuper, Win32: record}, ""},
		{"record with kitty", "\x1b[>1u", Key{Code: KeyEnter, Mods: ModShift, Win32: record}, "\x1b[13;2u"},
	}
	for _, c := range cases {
		if got := encodeKey(t, emulatorWith(t, c.output), c.key, TargetConPTY); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
