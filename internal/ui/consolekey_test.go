// Cases marked with a name of herdr are adapted from its tests
// (src/client/input/windows_vti.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func TestConsoleKeyMeaning(t *testing.T) {
	const numLock, ctrlAlt = 0x20, tea.ModCtrl | tea.ModAlt
	based := func(k consoleKey, base rune) consoleKey { k.base = base; return k }
	tests := []struct {
		name string
		in   consoleKey
		want tea.Key
		dead bool
	}{
		{"letter", downKey('A', 30, 'a', numLock), tea.Key{Code: 'a', Text: "a"}, false},
		{"shifted letter", downKey('A', 30, 'A', stateShift), tea.Key{Code: 'a', ShiftedCode: 'A', Text: "A", Mod: tea.ModShift}, false},
		{"umlaut", downKey(0xde, 40, 'ä', 0), tea.Key{Code: 'ä', Text: "ä"}, false},
		{"space", downKey(vkSpace, 57, ' ', 0), tea.Key{Code: ' ', Text: " "}, false},
		{"keypad", downKey(0x65, 76, '5', numLock), tea.Key{Code: '5', Text: "5"}, false},
		{"vti_win32_input_mode_non_us_shifted_text_preserves_generated_text", downKey('7', 8, '/', stateShift),
			tea.Key{Code: '/', Text: "/", Mod: tea.ModShift}, false},
		{"alt+shift+symbol", downKey(0xbf, 53, '?', stateLeftAlt|stateShift), tea.Key{Code: '?', Mod: tea.ModAlt}, false},
		{"left alt command", downKey('A', 30, 'a', stateLeftAlt), tea.Key{Code: 'a', Mod: tea.ModAlt}, false},
		{"control command", downKey('A', 30, 1, stateLeftCtrl), tea.Key{Code: 'a', Mod: tea.ModCtrl}, false},
		{"ctrl+alt command", downKey('A', 30, 0, stateLeftCtrl|stateLeftAlt), tea.Key{Code: 'a', Mod: ctrlAlt}, false},

		{"vti_altgr_printable_key_is_not_terminal_alt_prefix", downKey('2', 3, '@', stateAltGr), tea.Key{Code: '@', Text: "@"}, false},
		{"altgr as ctrl+alt", downKey('Q', 16, '@', stateLeftCtrl|stateLeftAlt), tea.Key{Code: '@', Text: "@"}, false},
		{"shift altgr", downKey('7', 8, '{', stateAltGr|stateShift), tea.Key{Code: '{', Text: "{", Mod: tea.ModShift}, false},
		{"altgr that types nothing", downKey('B', 48, 0, stateAltGr), tea.Key{Code: 'b'}, true},
		{"vti_altgr_dead_key_preserves_native_record_without_command_modifiers", downKey('4', 5, 0, stateAltGr), tea.Key{Code: '4'}, true},
		{"vti_us_international_dead_key_only_emits_composed_text", downKey('6', 7, 0, stateShift|numLock),
			tea.Key{Code: '6', Mod: tea.ModShift}, true},
		{"dead symbol", based(downKey(0xdc, 41, 0, 0), '^'), tea.Key{Code: '^'}, true},
		{"altgr_is_ctrl_alt_only_on_keys_that_never_type_characters", downKey(0x21, 73, 0, stateAltGr), tea.Key{Code: tea.KeyPgUp, Mod: ctrlAlt}, false},
		{"altgr space", downKey(vkSpace, 57, 0, stateAltGr), tea.Key{Code: ' ', Mod: ctrlAlt}, false},
		{"vti_right_alt_special_key_preserves_alt_modifier", downKey(0x26, 72, 0, stateRightAlt), tea.Key{Code: tea.KeyUp, Mod: tea.ModAlt}, false},

		{"ctrl+space", downKey(vkSpace, 57, 0, stateLeftCtrl), tea.Key{Code: ' ', Mod: tea.ModCtrl}, false},
		{"vti_control_records_keep_physical_digit_identity", downKey('6', 7, 0x1e, stateLeftCtrl), tea.Key{Code: '6', Mod: tea.ModCtrl}, false},
		{"ctrl+backslash", downKey(0xdc, 43, 0x1c, stateLeftCtrl), tea.Key{Code: '\\', Mod: tea.ModCtrl}, false},
		{"vti_ctrl_oem_record_uses_resolved_layout_character", based(downKey(0xbf, 53, 0, stateLeftCtrl), 'ß'),
			tea.Key{Code: 'ß', Mod: tea.ModCtrl}, false},
		{"ctrl+bracket", downKey(0xdb, 26, 0x1b, stateLeftCtrl), tea.Key{Code: tea.KeyEscape}, false},
		{"ctrl+break", downKey(3, 70, 3, stateLeftCtrl), tea.Key{Code: 'c', Mod: tea.ModCtrl}, false},
		{"vti_ctrl_enter_return_lf_record_preserves_ctrl_enter", downKey(0x0d, 28, '\n', stateLeftCtrl), tea.Key{Code: tea.KeyEnter, Mod: tea.ModCtrl}, false},

		{"left shift", downKey(vkShift, 42, 0, stateShift), tea.Key{Code: tea.KeyLeftShift, Mod: tea.ModShift}, false},
		{"right shift", downKey(vkShift, 54, 0, stateShift), tea.Key{Code: tea.KeyRightShift, Mod: tea.ModShift}, false},
		{"right ctrl", downKey(vkControl, 29, 0, stateRightCtrl|stateEnhanced), tea.Key{Code: tea.KeyRightCtrl, Mod: tea.ModCtrl}, false},
		{"f12", downKey(0x7b, 88, 0, 0), tea.Key{Code: tea.KeyF12}, false},
	}
	for _, tt := range tests {
		got, ok := tt.in.host()
		record := api.Win32Key{VirtualKey: tt.in.key, ScanCode: tt.in.scan, Unicode: tt.in.char, ControlState: tt.in.state}
		if !ok || got.Key != tt.want || got.dead != tt.dead || *got.record != record {
			t.Errorf("%s: got %+v, %t", tt.name, got, ok)
		}
	}
	for _, k := range []consoleKey{downKey(0x66, 77, 0, stateLeftAlt), downKey(0xbf, 53, 0, stateLeftCtrl), downKey(0x5f, 95, 0, 0)} {
		if got, ok := k.host(); ok {
			t.Errorf("%+v became %+v", k, got)
		}
	}
}

// console sends the records through the console input and Bubble Tea's parser.
func (f *fixture) console(records ...consoleKey) {
	f.t.Helper()
	var c consoleInput
	for _, k := range win32(records...) {
		c.record(k)
	}
	c.flush()
	f.send(messages(f.t, strings.NewReader(string(c.out)))...)
}

func paneKey(pane state.ID, k api.Key) string {
	k.FromBytes = true
	params, err := json.Marshal(api.PaneKey{Pane: pane, Key: k})
	if err != nil {
		panic(err)
	}
	return api.MethodPaneKey + " " + string(params)
}

func TestConsoleRecordsReachTheProgram(t *testing.T) {
	f := start(t, wide, 25, onePane)
	pane := f.client.Focused()
	shift := api.Win32Key{VirtualKey: vkShift, ScanCode: 42, ControlState: stateShift}
	shiftUp := api.Win32Key{VirtualKey: vkShift, ScanCode: 42}
	f.console(downKey(vkShift, 42, 0, stateShift), downKey('7', 8, '/', stateShift),
		upKey(vkShift, 42, 0, 0), upKey('7', 8, '7', 0))
	f.want(
		paneKey(pane, api.Key{Code: api.KeyLeftShift, Mods: api.ModShift, Win32: &shift}),
		paneKey(pane, api.Key{Rune: '/', Text: "/", Mods: api.ModShift,
			Win32: &api.Win32Key{VirtualKey: '7', ScanCode: 8, Unicode: '/', ControlState: stateShift}}),
		paneKey(pane, api.Key{Code: api.KeyLeftShift, Action: api.KeyRelease, Win32: &shiftUp}),
		// It is the release of the key that was pressed, whatever it types now.
		paneKey(pane, api.Key{Rune: '/', Action: api.KeyRelease,
			Win32: &api.Win32Key{VirtualKey: '7', ScanCode: 8, Unicode: '7'}}),
	)

	held := api.Win32Key{VirtualKey: 'A', ScanCode: 30, Unicode: 'a'}
	press := downKey('A', 30, 'a', 0)
	press.repeat = 2
	f.console(press, upKey('A', 30, 'a', 0))
	f.want(
		paneKey(pane, api.Key{Rune: 'a', Text: "a", Win32: &held}),
		paneKey(pane, api.Key{Rune: 'a', Text: "a", Action: api.KeyRepeat, Win32: &held}),
		paneKey(pane, api.Key{Rune: 'a', Action: api.KeyRelease, Win32: &held}),
	)

	dead := api.Win32Key{VirtualKey: '6', ScanCode: 7, ControlState: stateShift}
	f.console(downKey('6', 7, 0, stateShift), upKey('6', 7, 0, stateShift))
	f.want(
		paneKey(pane, api.Key{Rune: '6', Mods: api.ModShift, Composing: true, Win32: &dead}),
		paneKey(pane, api.Key{Rune: '6', Mods: api.ModShift, Action: api.KeyRelease, Composing: true, Win32: &dead}),
	)

	f.console(upKey('X', 45, 'x', 0)) // its press came before the client
	f.want()
}

func TestConsoleRecordsWorkInTheClient(t *testing.T) {
	f := start(t, wide, 25, twoTabs)
	pane, next := f.client.Focused(), f.client.Spaces()[0].Tabs[1].ID
	ctrl, ctrlUp := downKey(vkControl, 29, 0, stateLeftCtrl), upKey(vkControl, 29, 0, 0)
	b, bUp := downKey('B', 48, 2, stateLeftCtrl), upKey('B', 48, 2, stateLeftCtrl)
	// AltGr+B is neither the prefix nor anything else for the client.
	f.console(downKey(vkControl, 29, 0, stateLeftCtrl), downKey(vkMenu, 56, 0, stateAltGr|stateEnhanced),
		downKey('B', 48, 0, stateAltGr), upKey('B', 48, 0, stateAltGr),
		upKey(vkControl, 29, 0, stateRightAlt|stateEnhanced), upKey(vkMenu, 56, 0, stateEnhanced))
	if f.lists() {
		t.Error("AltGr+B is taken for the prefix")
	}
	f.requests()

	// Releases, modifiers and a dead key leave the prefix alone.
	f.console(ctrl, b, bUp, ctrlUp, downKey('6', 7, 0, stateShift), upKey('6', 7, 0, stateShift))
	if !f.lists() || f.goList().used {
		t.Error("the next key is not the first one after the prefix")
	}
	f.console(downKey('N', 49, 'n', 0), upKey('N', 49, 'n', 0))
	f.want(
		paneKey(pane, api.Key{Code: api.KeyLeftCtrl, Mods: api.ModCtrl,
			Win32: &api.Win32Key{VirtualKey: vkControl, ScanCode: 29, ControlState: stateLeftCtrl}}),
		paneKey(pane, api.Key{Code: api.KeyLeftCtrl, Mods: api.ModCtrl, Action: api.KeyRelease, Win32: &api.Win32Key{VirtualKey: vkControl, ScanCode: 29}}),
		`tab.select {"id":"`+string(next)+`"}`,
	)

	f.model.show(&dialog{title: "Ask", buttons: []string{"OK"}, picks: []func(*Model){nil}})
	f.console(downKey(vkShift, 42, 0, stateShift), upKey(vkShift, 42, 0, 0))
	if f.model.pop == nil {
		t.Error("Shift closed the dialog")
	}
	f.console(downKey(vkEscape, 1, 0x1b, 0), upKey(vkEscape, 1, 0x1b, 0))
	if f.model.pop != nil {
		t.Error("Escape did not close the dialog")
	}
	f.want()
}

func TestLettingGoOfConsoleKeys(t *testing.T) {
	f := start(t, wide, 25, onePane)
	pane := f.client.Focused()
	f.console(downKey(vkControl, 29, 0, stateRightCtrl|stateEnhanced), downKey('A', 30, 1, stateRightCtrl))
	f.requests()
	f.send(tea.BlurMsg{})
	f.want(
		paneKey(pane, api.Key{Rune: 'a', Mods: api.ModCtrl, Action: api.KeyRelease,
			Win32: &api.Win32Key{VirtualKey: 'A', ScanCode: 30, Unicode: 1, ControlState: stateRightCtrl}}),
		paneKey(pane, api.Key{Code: api.KeyRightCtrl, Mods: api.ModCtrl, Action: api.KeyRelease,
			Win32: &api.Win32Key{VirtualKey: vkControl, ScanCode: 29, ControlState: stateEnhanced}}),
		`client.focus {"focused":false}`,
	)
}
