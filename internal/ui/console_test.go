// Cases marked with a name of herdr are adapted from its tests
// (src/client/input/windows_vti.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
	"unicode/utf16"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// chars are the records of characters that a console in VT input mode writes.
func chars(text string) (out []consoleKey) {
	for _, unit := range utf16.Encode([]rune(text)) {
		out = append(out, consoleKey{char: unit, down: true, repeat: 1})
	}
	return out
}

// win32 are the records of keys as a console in Win32 input mode writes them.
func win32(keys ...consoleKey) (out []consoleKey) {
	for _, k := range keys {
		down := 0
		if k.down {
			down = 1
		}
		out = append(out, chars(fmt.Sprintf("\x1b[%d;%d;%d;%d;%d;%d_", k.key, k.scan, k.char, down, k.state, max(k.repeat, 1)))...)
	}
	return out
}

func downKey(key, scan uint16, char rune, state uint32) consoleKey {
	return consoleKey{key: key, scan: scan, char: uint16(char), down: true, state: state}
}

func upKey(key, scan uint16, char rune, state uint32) consoleKey {
	return consoleKey{key: key, scan: scan, char: uint16(char), state: state}
}

// messages reads what the console input wrote like Bubble Tea.
func messages(t *testing.T, in io.Reader) (out []tea.Msg) {
	t.Helper()
	events := make(chan uv.Event, 1000)
	r := uv.NewTerminalReader(in, "")
	r.EscTimeout = time.Minute // on a slow machine the default splits a sequence, and the end of in waits for nothing
	if err := r.StreamEvents(t.Context(), events); err != nil {
		t.Fatal(err)
	}
	close(events)
	for e := range events {
		var msg tea.Msg = e
		switch e := e.(type) {
		case uv.PasteStartEvent, uv.PasteEndEvent:
			continue
		case uv.KeyPressEvent:
			msg = tea.KeyPressMsg(e)
		case uv.PasteEvent:
			msg = tea.PasteMsg(e)
		case uv.TerminalVersionEvent:
			msg = consoleFilter(nil, tea.TerminalVersionMsg(e))
		}
		out = append(out, msg)
	}
	return out
}

func describe(msgs []tea.Msg) (out []string) {
	for _, msg := range msgs {
		switch msg := msg.(type) {
		case consoleKey:
			what := "up"
			if msg.down {
				what = "down"
			}
			out = append(out, fmt.Sprintf("%s %d;%d;%d;%d;%d", what, msg.key, msg.scan, msg.char, msg.state, max(msg.repeat, 1)))
		case tea.KeyPressMsg:
			out = append(out, fmt.Sprintf("press %s %q", msg.Keystroke(), msg.Text))
		case tea.PasteMsg:
			out = append(out, fmt.Sprintf("paste %q", msg.Content))
		default:
			out = append(out, strings.TrimPrefix(fmt.Sprintf("%T %v", msg, msg), "uv."))
		}
	}
	return out
}

type consoleCase struct {
	name string
	keys []consoleKey
	want []string
}

var (
	keyA, keyAUp     = downKey('A', 30, 'a', 0), upKey('A', 30, 'a', 0)
	keyEsc, keyEscUp = downKey(vkEscape, 1, 0x1b, 0), upKey(vkEscape, 1, 0x1b, 0)
)

// nested are characters that the console codes like keys, as in herdr's
// vti_win32_input_mode_encoded_raw_bytes.
func nested(text string) []consoleKey { return win32(chars(text)...) }

func join(records ...[]consoleKey) []consoleKey { return slices.Concat(records...) }

var consoleKeyCases = []consoleCase{
	{"press and release", win32(keyA, keyAUp), []string{"down 65;30;97;0;1", "up 65;30;97;0;1"}},
	{"plain records", []consoleKey{keyA, keyAUp}, []string{"down 65;30;97;0;1", "up 65;30;97;0;1"}},
	{"grouped presses", win32(consoleKey{key: 'A', scan: 30, char: 'a', down: true, repeat: 3}), []string{"down 65;30;97;0;3"}},
	{"altgr", win32(downKey('Q', 16, '@', stateAltGr)), []string{"down 81;16;64;9;1"}},
	{"characters", chars("aÄ\r"), []string{`press a "a"`, `press Ä "Ä"`, `press enter ""`}},
	{"characters coded as keys", nested("ä"), []string{`press ä "ä"`}},
	{"release of a character", win32(upKey(0, 0, 'a', 0)), nil},
	{"arrow", chars("\x1b[A"), []string{`press up ""`}},
	{"alt+x", chars("\x1bx"), []string{`press alt+x ""`}},
	{"ctrl+space as a character", chars("\x00"), []string{`press ctrl+space ""`}},
	{"ctrl+space with a key", []consoleKey{downKey('2', 0, 0, stateLeftCtrl)}, []string{`press ctrl+space ""`}},
	{"key made up without a scan code", []consoleKey{downKey(0x26, 0, 0, 0)}, []string{"down 38;0;0;0;1"}},
	{"surrogate pair", chars("\U0001f600x"), []string{`press 😀 "😀"`, `press x "x"`}},
	{"vti_semantic_surrogate_pair_preserves_emoji",
		[]consoleKey{downKey(vkPacket, 0, 0xd83d, 0), upKey(vkPacket, 0, 0xd83d, 0), downKey(vkPacket, 0, 0xde42, 0)},
		[]string{`press 🙂 "🙂"`}},
	{"vti_ime_virtual_keys_keep_semantic_path", win32(downKey(vkProcess, 18, 'é', 0)), []string{`press é "é"`}},
	{"vti_win32_input_mode_marks_ime_commit_as_text", win32(downKey(0, 0, '你', 0)), []string{`press 你 "你"`}},
	{"vti_alt_code_unicode_on_alt_release_is_preserved", win32(upKey(vkMenu, 56, 'é', 0)),
		[]string{`press é "é"`, "up 18;56;0;0;1"}},
	{"vti_synthetic_shift_enter_record_preserves_shift_modifier", []consoleKey{downKey(0, 0, '\r', stateShift)},
		[]string{`press shift+enter ""`}},
}

var consoleSequenceCases = []consoleCase{
	{"escape", win32(keyEsc, keyEscUp), []string{"down 27;1;27;0;1", "up 27;1;27;0;1"}},
	{"escape character", chars("\x1b"), []string{`press esc ""`}},
	{"escape character before a key", join(chars("\x1b"), win32(keyA)), []string{`press esc ""`, "down 65;30;97;0;1"}},
	{"vti_physical_escape_flushes_older_raw_escape_first", []consoleKey{downKey(vkEscape, 0, 0, 0), keyEsc},
		[]string{`press esc ""`, "down 27;1;27;0;1"}},
	{"vti_ctrl_bracket_record_flushes_to_escape_after_idle", win32(downKey(0xdb, 26, 0x1b, stateLeftCtrl)),
		[]string{"down 219;26;27;8;1"}},
	{"vti_physical_escape_prefix_still_parses_sgr_mouse_reports", join([]consoleKey{keyEsc}, chars("[<5;36;21M")),
		[]string{"MouseClickEvent shift+middle"}},
	{"vti_ctrl_bracket_escape_starts_mouse_sequence",
		join([]consoleKey{downKey(0xdb, 26, 0x1b, stateLeftCtrl)}, chars("[<35;48;26M")), []string{"MouseMotionEvent motion"}},
	{"escape held while the mouse moves", join(win32(keyEsc), chars("\x1b[<35;48;26M"), win32(keyEscUp)),
		[]string{"down 27;1;27;0;1", "MouseMotionEvent motion", "up 27;1;27;0;1"}},
	{"vti_win32_input_mode_leaves_mouse_sequence_for_raw_parser", join(win32(keyA), chars("\x1b[<35;48;26M"), win32(keyAUp)),
		[]string{"down 65;30;97;0;1", "MouseMotionEvent motion", "up 65;30;97;0;1"}},
	{"vti_win32_input_mode_encoded_mouse_sequence", nested("\x1b[<35;48;26M"), []string{"MouseMotionEvent motion"}},
	{"sequence that starts like a key", chars("\x1b[1;5D\x1b[5~"), []string{`press ctrl+left ""`, `press pgup ""`}},
}

var consolePasteCases = []consoleCase{
	{"vti_bracketed_paste_records_emit_single_paste", chars("\x1b[200~alpha\rbravo\rcharlie\x1b[201~"),
		[]string{`paste "alpha\rbravo\rcharlie"`}},
	{"vti_win32_input_mode_bracketed_paste_key_records_emit_single_paste",
		nested("\x1b[200~About\ragent.\x1b[201~"), []string{`paste "About\ragent."`}},
	{"vti_win32_input_mode_decoded_paste_handles_shift_repeats_and_releases", join(nested("\x1b[200~"),
		win32(consoleKey{key: 'A', scan: 30, char: 'A', down: true, state: stateShift, repeat: 2}, upKey('A', 30, 'A', stateShift)),
		nested("\x1b[201~"), win32(keyA)), []string{`paste "AA"`, "down 65;30;97;0;1"}},
	{"vti_reported_wezterm_paste_preserves_clipboard_text", join(chars("\x1b[200~"), win32(keyA, keyAUp,
		downKey(vkControl, 29, 0, stateLeftCtrl), downKey(0x0d, 28, '\n', stateLeftCtrl), upKey(0x0d, 28, '\n', stateLeftCtrl),
		upKey(vkControl, 29, 0, 0), downKey('B', 48, 'b', 0), upKey('B', 48, 'b', 0)), chars("\x1b[201~")),
		[]string{`paste "a\nb"`}},
	{"vti_surrogate_pair_paste_preserves_emoji", chars("\x1b[200~🙂\x1b[201~"), []string{`paste "🙂"`}},
}

func TestConsoleInput(t *testing.T) {
	for _, tt := range slices.Concat(consoleKeyCases, consoleSequenceCases, consolePasteCases) {
		t.Run(tt.name, func(t *testing.T) {
			var c consoleInput
			for _, k := range tt.keys {
				c.record(k)
			}
			c.flush()
			if got := describe(messages(t, bytes.NewReader(c.out))); !slices.Equal(got, tt.want) {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
			if got := describe(messages(t, iotest.OneByteReader(bytes.NewReader(c.out)))); !slices.Equal(got, tt.want) {
				t.Errorf("byte by byte got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestConsoleInputEvents(t *testing.T) {
	var c consoleInput
	c.focus(true)
	c.resize(80, 24)
	c.record(downKey(0, 0, 0x1b, 0))
	if !c.waiting() {
		t.Error("an Escape that may start a sequence was passed on")
	}
	c.focus(false)
	if got, want := string(c.out), "\x1b[I\x1b[8;24;80t\x1b[27u\x1b[O"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
