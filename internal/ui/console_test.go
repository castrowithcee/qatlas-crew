package ui

import "testing"

func TestConsoleInput(t *testing.T) {
	tests := []struct {
		name string
		keys []consoleKey
		want string
	}{
		{"shift and quote", []consoleKey{{key: vkShift, state: 0x10}, {key: 0xde, char: '"', state: 0x10}}, `"`},
		{"ctrl and shift alone", []consoleKey{{key: vkControl, state: stateLeftCtrl}, {key: vkShift, state: stateLeftCtrl | 0x10}}, ""},
		{"key without a sequence", []consoleKey{{key: 0xad}}, ""},
		{"ctrl+space as a sequence", []consoleKey{{}}, "\x00"},
		{"ctrl+space with its key", []consoleKey{{key: vkControl, state: stateLeftCtrl}, {key: '2', state: stateLeftCtrl}}, "\x00"},
		{"arrow", []consoleKey{{char: 0x1b}, {char: '['}, {char: 'A'}}, "\x1b[A"},
		{"surrogate pair", []consoleKey{{char: 0xd83d}, {char: 0xde00}, {char: 'x'}}, "\U0001f600x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c consoleInput
			for _, k := range tt.keys {
				c.press(k)
			}
			if got := string(c.out); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConsoleInputEvents(t *testing.T) {
	var c consoleInput
	c.focus(true)
	c.resize(80, 24)
	c.focus(false)
	if got, want := string(c.out), "\x1b[I\x1b[8;24;80t\x1b[O"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
