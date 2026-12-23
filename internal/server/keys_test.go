package server

import (
	"fmt"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

func TestAProgramWithAllKeyboardModesGetsPressAndRelease(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	term.print(t, "\x1b[>31u")
	c.waitScreenStatus(pane, "all keys wanted", func(s proto.Status) bool { return s.AllKeys })
	for _, tc := range []struct {
		key            api.Key
		press, release string
	}{
		{api.Key{Rune: 'a', Text: "a"}, "\x1b[97;;97u", "\x1b[97;1:3u"},
		{api.Key{Code: api.KeyEnter}, "\x1b[13u", "\x1b[13;1:3u"},
		{api.Key{Code: api.KeyLeftShift, Mods: api.ModShift}, "\x1b[57441;2u", "\x1b[57441;2:3u"},
		{api.Key{Code: api.KeyRightShift, Mods: api.ModShift}, "\x1b[57447;2u", "\x1b[57447;2:3u"},
		{api.Key{Code: api.KeyLeftCtrl, Mods: api.ModCtrl}, "\x1b[57442;5u", "\x1b[57442;5:3u"},
		{api.Key{Code: api.KeyRightCtrl, Mods: api.ModCtrl}, "\x1b[57448;5u", "\x1b[57448;5:3u"},
		{api.Key{Code: api.KeyLeftAlt, Mods: api.ModAlt}, "\x1b[57443;3u", "\x1b[57443;3:3u"},
		{api.Key{Code: api.KeyRightAlt, Mods: api.ModAlt}, "\x1b[57449;3u", "\x1b[57449;3:3u"},
		{api.Key{Code: api.KeyLeftSuper, Mods: api.ModSuper}, "\x1b[57444;9u", "\x1b[57444;9:3u"},
		{api.Key{Code: api.KeyRightSuper, Mods: api.ModSuper}, "\x1b[57450;9u", "\x1b[57450;9:3u"},
	} {
		c.sends(term, tc.press, api.MethodPaneKey, api.PaneKey{Pane: pane, Key: tc.key})
		up := tc.key
		up.Action = api.KeyRelease
		c.sends(term, tc.release, api.MethodPaneKey, api.PaneKey{Pane: pane, Key: up})
	}
	term.print(t, "\x1b[<u")
	c.waitScreenStatus(pane, "all keys not wanted", func(s proto.Status) bool { return !s.AllKeys })
}

// The client may run on Windows and the program elsewhere.
func TestAConsoleRecordChangesNothingForATerminal(t *testing.T) {
	if inputTarget() == vt.TargetConPTY {
		t.Skip("programs get the record")
	}
	_, _, c, term, pane := onePane(t)
	slash := api.Key{Rune: '/', Text: "/", Mods: api.ModShift, FromBytes: true,
		Win32: &api.Win32Key{VirtualKey: '7', ScanCode: 8, Unicode: '/', ControlState: 0x10}}
	dead := api.Key{Rune: '6', Mods: api.ModShift, FromBytes: true, Composing: true,
		Win32: &api.Win32Key{VirtualKey: '6', ScanCode: 7, ControlState: 0x10}}
	sends := func(press, release string, key api.Key) {
		t.Helper()
		c.sends(term, press, api.MethodPaneKey, api.PaneKey{Pane: pane, Key: key})
		key.Action, key.Text = api.KeyRelease, ""
		c.sends(term, release, api.MethodPaneKey, api.PaneKey{Pane: pane, Key: key})
	}
	sends("/", "", slash)
	sends("", "", dead)
	term.print(t, "\x1b[>31u")
	c.waitScreenStatus(pane, "all keys wanted", func(s proto.Status) bool { return s.AllKeys })
	sends("\x1b[47;2;47u", "\x1b[47;2:3u", slash)
	sends("", "", dead)
}

func TestModifiersAndReleasesLeaveTheViewScrolled(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	term.print(t, lines(100))
	c.waitScreen(pane, "line 99")
	offset := func(want uint32) {
		t.Helper()
		c.waitScreenStatus(pane, fmt.Sprintf("offset %d", want), func(s proto.Status) bool { return s.Scroll.Offset == want })
	}
	key := func(k api.Key) { c.must(api.MethodPaneKey, api.PaneKey{Pane: pane, Key: k}, nil) }
	c.must(api.MethodPaneScroll, api.PaneScroll{Pane: pane, Lines: 10}, nil)
	key(api.Key{Code: api.KeyLeftShift, Mods: api.ModShift})
	key(api.Key{Code: api.KeyLeftShift, Action: api.KeyRelease})
	key(api.Key{Code: api.KeyCapsLock})
	key(api.Key{Rune: 'x', Text: "x", Action: api.KeyRelease})
	c.must(api.MethodPaneScroll, api.PaneScroll{Pane: pane, Lines: 1}, nil)
	offset(11)
	key(api.Key{Rune: 'x', Text: "x"})
	offset(0)
}
