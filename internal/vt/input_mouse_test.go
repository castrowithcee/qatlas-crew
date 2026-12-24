// The mouse report cases in this file are adapted from herdr
// (src/pane/terminal.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package vt

import "testing"

func TestEncodeMouse(t *testing.T) {
	at := func(a MouseAction, b MouseButton, col, row uint16) Mouse {
		return Mouse{Action: a, Button: b, Col: col, Row: row}
	}
	shiftDrag := at(MouseMotion, ButtonLeft, 4, 6)
	shiftDrag.Mods = ModShift
	cases := []struct {
		name, output string
		mouse        Mouse
		want         string
	}{
		{"release SGR", "\x1b[?1000h\x1b[?1006h", at(MouseRelease, ButtonLeft, 11, 9), "\x1b[<0;12;10m"},
		{"drag", "\x1b[?1002h\x1b[?1006h", shiftDrag, "\x1b[<36;5;7M"},
		{"drag without motion mode", "\x1b[?1000h\x1b[?1006h", at(MouseMotion, ButtonLeft, 4, 6), ""},
		{"move", "\x1b[?1003h\x1b[?1006h", at(MouseMotion, ButtonNone, 4, 6), "\x1b[<35;5;7M"},
		{"move without any mode", "\x1b[?1002h\x1b[?1006h", at(MouseMotion, ButtonNone, 4, 6), ""},
		{"no mouse mode", "", at(MousePress, ButtonLeft, 0, 0), ""},
		{"X10 press", "\x1b[?9h", at(MousePress, ButtonLeft, 0, 0), "\x1b[M !!"},
		{"X10 release", "\x1b[?9h", at(MouseRelease, ButtonLeft, 0, 0), ""},
		{"normal right press", "\x1b[?1000h", at(MousePress, ButtonRight, 1, 2), "\x1b[M\"\"#"},
		{"normal release", "\x1b[?1000h", at(MouseRelease, ButtonRight, 1, 2), "\x1b[M#\"#"},
		{"wheel is not a button", "\x1b[?1000h", at(MousePress, WheelUp, 0, 0), ""},
	}
	for _, c := range cases {
		got, err := emulatorWith(t, c.output).EncodeMouse(c.mouse)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestEncodeMouseSGRPixels(t *testing.T) {
	e := newEmulator(t, 80, 24)
	mustResize(t, e, 80, 24, 10, 20)
	e.Write([]byte("\x1b[?1003h\x1b[?1006h\x1b[?1016h"))
	for _, c := range []struct {
		mouse Mouse
		want  string
	}{
		{Mouse{Action: MouseMotion, HasPixels: true, X: 48, Y: 139}, "\x1b[<35;48;139M"},
		{Mouse{Action: MouseMotion, Col: 4, Row: 6}, "\x1b[<35;45;130M"},
		// Case of herdr: the first pixel of a cell, then cells of another size.
		{Mouse{Action: MouseMotion, Col: 0, Row: 0, Offset: CellOffset{Width: 10, Height: 20}}, "\x1b[<35;1;1M"},
		{Mouse{Action: MouseMotion, Col: 4, Row: 6, Offset: CellOffset{X: 10, Y: 39, Width: 20, Height: 40}},
			"\x1b[<35;46;140M"},
		// Outside the cell is its edge, the last pixel of the pane included.
		{Mouse{Action: MouseMotion, Col: 79, Row: 23, Offset: CellOffset{X: 999, Y: 999, Width: 10, Height: 20}},
			"\x1b[<35;800;480M"},
		{Mouse{Action: MouseMotion, Col: 4, Row: 6, Offset: CellOffset{X: -5, Y: -5, Width: 10, Height: 20}},
			"\x1b[<35;41;121M"},
	} {
		got, err := e.EncodeMouse(c.mouse)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%+v: got %q, want %q", c.mouse, got, c.want)
		}
	}
}

func TestWheel(t *testing.T) {
	cases := []struct {
		name, output string
		button       MouseButton
		route        WheelRoute
		bytes        string
		lines        int
	}{
		{"report", "\x1b[?1000h\x1b[?1006h", WheelUp, WheelToProgram, "\x1b[<64;12;10M", 0},
		{"report wins over arrows", "\x1b[?1049h\x1b[?1007h\x1b[?1000h\x1b[?1006h", WheelDown,
			WheelToProgram, "\x1b[<65;12;10M", 0},
		{"arrows", "\x1b[?1049h\x1b[?1007h", WheelUp, WheelAsArrows, "\x1b[A", 0},
		{"arrows application mode", "\x1b[?1049h\x1b[?1007h\x1b[?1h", WheelDown, WheelAsArrows, "\x1bOB", 0},
		{"arrows sideways", "\x1b[?1049h\x1b[?1007h", WheelLeft, WheelAsArrows, "", 0},
		{"alternate screen without 1007", "\x1b[?1049h\x1b[?1007l", WheelUp, WheelScrollback, "", 3},
		{"scrollback up", "", WheelUp, WheelScrollback, "", 3},
		{"scrollback down", "", WheelDown, WheelScrollback, "", -3},
		{"scrollback sideways", "", WheelRight, WheelScrollback, "", 0},
	}
	for _, c := range cases {
		got, err := emulatorWith(t, c.output).Wheel(Mouse{Button: c.button, Col: 11, Row: 9}, TargetUnix)
		if err != nil {
			t.Fatal(err)
		}
		if got.Route != c.route || string(got.Bytes) != c.bytes || got.Lines != c.lines {
			t.Errorf("%s: got %d %q %d, want %d %q %d",
				c.name, got.Route, got.Bytes, got.Lines, c.route, c.bytes, c.lines)
		}
	}
	got, err := emulatorWith(t, "").Wheel(Mouse{Button: WheelDown, Lines: 7}, TargetUnix)
	if err != nil || got.Lines != -7 {
		t.Errorf("7 lines a step: %d, %v", got.Lines, err)
	}
}
