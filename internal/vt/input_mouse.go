// Mouse positions and the three ways of the wheel follow herdr
// (src/pane/input.rs, src/pane.rs and src/pane/terminal.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package vt

import (
	"cmp"

	"go.mitchellh.com/libghostty"
)

// MouseAction says what the mouse did. A motion with a button is a drag.
type MouseAction int

// Mouse actions.
const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMotion
)

// MouseButton is the button of a mouse event.
type MouseButton int

// Mouse buttons. The wheel "buttons" are only used with Wheel.
const (
	ButtonNone MouseButton = iota
	ButtonLeft
	ButtonMiddle
	ButtonRight
	WheelUp
	WheelDown
	WheelLeft
	WheelRight
)

var ghosttyButtons = map[MouseButton]libghostty.MouseButton{
	ButtonLeft:   libghostty.MouseButtonLeft,
	ButtonMiddle: libghostty.MouseButtonMiddle,
	ButtonRight:  libghostty.MouseButtonRight,
	WheelUp:      libghostty.MouseButtonFour,
	WheelDown:    libghostty.MouseButtonFive,
	WheelLeft:    libghostty.MouseButtonSix,
	WheelRight:   libghostty.MouseButtonSeven,
}

// Mouse is one mouse event on the pane.
type Mouse struct {
	Action MouseAction
	Button MouseButton
	Mods   Mods
	// Col and Row are the cell, counted from 0.
	Col, Row uint16
	// HasPixels says that X and Y hold the exact position in pixels.
	HasPixels bool
	X, Y      uint32
	// Offset places the pointer within the cell, for programs that want pixels.
	Offset CellOffset
	// Lines is how far one wheel step scrolls the scrollback, 0 for WheelScrollLines.
	Lines int
}

// CellOffset is a pixel within a cell of Width by Height pixels, counted from
// 0. Without a size it says nothing.
type CellOffset struct {
	X, Y, Width, Height int
}

// WheelRoute is where a wheel step goes.
type WheelRoute int

// Wheel routes.
const (
	// WheelToProgram sends a mouse report, the program asked for the mouse.
	WheelToProgram WheelRoute = iota
	// WheelAsArrows sends an arrow key: alternate screen with mode 1007.
	WheelAsArrows
	// WheelScrollback scrolls the pane's scrollback.
	WheelScrollback
)

// WheelScrollLines is the number of scrollback lines of one wheel step unless the Mouse says otherwise.
const WheelScrollLines = 3

// WheelResult is what one wheel step does.
type WheelResult struct {
	Route WheelRoute
	// Bytes go to the program, they may be empty.
	Bytes []byte
	// Lines is how far to scroll with WheelScrollback, positive is up.
	Lines int
}

var mouseModes = []libghostty.Mode{
	libghostty.ModeMouseEventX10, libghostty.ModeMouseEventNormal,
	libghostty.ModeMouseEventButton, libghostty.ModeMouseEventAny,
}

// EncodeMouse returns the report for a button or motion event, or nil if the
// program did not ask for it.
func (e *Emulator) EncodeMouse(m Mouse) ([]byte, error) {
	if m.Button >= WheelUp {
		return nil, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	reporting, err := e.mouseReporting()
	if err != nil || !reporting {
		return nil, err
	}
	if m.Action == MouseMotion && m.Button == ButtonNone {
		every, err := e.term.Mode(libghostty.ModeMouseEventAny)
		if err != nil || !every {
			return nil, err
		}
	}
	return e.mouseReport(m)
}

// Wheel routes one wheel step. The button of m gives the direction.
func (e *Emulator) Wheel(m Mouse, t Target) (WheelResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	route, err := e.wheelRoute()
	out := WheelResult{Route: route}
	if err != nil {
		return out, err
	}
	switch route {
	case WheelToProgram:
		m.Action = MousePress
		out.Bytes, err = e.mouseReport(m)
	case WheelAsArrows:
		if code, ok := map[MouseButton]KeyCode{WheelUp: KeyUp, WheelDown: KeyDown}[m.Button]; ok {
			out.Bytes, err = e.encodeKey(Key{Code: code}, t)
		}
	case WheelScrollback:
		lines := cmp.Or(m.Lines, WheelScrollLines)
		out.Lines = map[MouseButton]int{WheelUp: lines, WheelDown: -lines}[m.Button]
	}
	return out, err
}

func (e *Emulator) mouseReporting() (bool, error) {
	for _, mode := range mouseModes {
		if on, err := e.term.Mode(mode); err != nil || on {
			return on, err
		}
	}
	return false, nil
}

func (e *Emulator) wheelRoute() (WheelRoute, error) {
	reporting, err := e.mouseReporting()
	if err != nil || reporting {
		return WheelToProgram, err
	}
	screen, err := e.term.ActiveScreen()
	if err != nil {
		return WheelScrollback, err
	}
	arrows, err := e.term.Mode(libghostty.ModeMouseAlternateScroll)
	if screen == libghostty.ScreenAlternate && arrows {
		return WheelAsArrows, err
	}
	return WheelScrollback, err
}

func (e *Emulator) mouseReport(m Mouse) ([]byte, error) {
	enc, err := libghostty.NewMouseEncoder()
	if err != nil {
		return nil, err
	}
	defer enc.Close()
	if err := enc.SetFromTerminal(e.term); err != nil {
		return nil, err
	}
	pos, ok, err := e.placeMouse(enc, m)
	if err != nil || !ok {
		return nil, err
	}
	ev, err := libghostty.NewMouseEvent()
	if err != nil {
		return nil, err
	}
	defer ev.Close()
	actions := map[MouseAction]libghostty.MouseAction{
		MousePress: libghostty.MouseActionPress, MouseRelease: libghostty.MouseActionRelease,
		MouseMotion: libghostty.MouseActionMotion,
	}
	if err := ev.SetAction(actions[m.Action]); err != nil {
		return nil, err
	}
	if button, ok := ghosttyButtons[m.Button]; ok {
		err = ev.SetButton(button)
	} else {
		err = ev.ClearButton()
	}
	if err != nil {
		return nil, err
	}
	if err := ev.SetMods(ghosttyMods(m.Mods)); err != nil {
		return nil, err
	}
	if err := ev.SetPosition(pos); err != nil {
		return nil, err
	}
	return enc.Encode(ev)
}

// placeMouse gives the encoder a geometry and returns the event's position in
// it. Without SGR pixels and exact pixels the geometry is one unit per cell.
func (e *Emulator) placeMouse(enc *libghostty.MouseEncoder, m Mouse) (libghostty.MousePosition, bool, error) {
	var none libghostty.MousePosition
	cols, err := e.term.Cols()
	if err != nil {
		return none, false, err
	}
	rows, err := e.term.Rows()
	if err != nil || cols == 0 || rows == 0 {
		return none, false, err
	}
	pixels, err := e.term.Mode(libghostty.ModeMouseFormatSGRPixels)
	if err != nil {
		return none, false, err
	}
	if m.HasPixels || pixels {
		return e.placeMousePixels(enc, m, cols, rows, pixels)
	}
	pos := libghostty.MousePosition{X: float32(m.Col), Y: float32(m.Row)}
	return pos, true, enc.SetSize(libghostty.MouseEncoderSize{
		ScreenWidth: uint32(cols), ScreenHeight: uint32(rows), CellWidth: 1, CellHeight: 1,
	})
}

// placeMousePixels uses the pane's size in pixels. A cell without an exact
// position or offset stands for its center.
func (e *Emulator) placeMousePixels(
	enc *libghostty.MouseEncoder, m Mouse, cols, rows uint16, pixels bool,
) (libghostty.MousePosition, bool, error) {
	var none libghostty.MousePosition
	width, err := e.term.WidthPx()
	if err != nil {
		return none, false, err
	}
	height, err := e.term.HeightPx()
	if err != nil || width == 0 || height == 0 {
		return none, false, err
	}
	x, y := m.X, m.Y
	if !m.HasPixels {
		if m.Col >= cols || m.Row >= rows {
			return none, false, nil
		}
		x, y = cellCenter(m.Col, cols, width), cellCenter(m.Row, rows, height)
		if o := m.Offset; pixels && o.Width > 0 && o.Height > 0 {
			x, y = cellPixel(m.Col, cols, width, o.X, o.Width), cellPixel(m.Row, rows, height, o.Y, o.Height)
		}
	}
	if pixels {
		if err := enc.SetFormat(libghostty.MouseFormatSGRPixels); err != nil {
			return none, false, err
		}
	}
	pos := libghostty.MousePosition{X: float32(x), Y: float32(y)}
	return pos, true, enc.SetSize(libghostty.MouseEncoderSize{
		ScreenWidth: width, ScreenHeight: height,
		CellWidth: width / uint32(cols), CellHeight: height / uint32(rows),
	})
}

// cellCenter is the middle pixel of cell index out of count over extent.
func cellCenter(index, count uint16, extent uint32) uint32 {
	start := uint64(index) * uint64(extent) / uint64(count)
	end := (uint64(index) + 1) * uint64(extent) / uint64(count)
	return uint32(start + (end-start)/2)
}

// cellPixel scales pixel at of a cell that is of pixels wide into cell index,
// and keeps it inside. As in herdr, the result counts from 1.
func cellPixel(index, count uint16, extent uint32, at, of int) uint32 {
	start := uint64(index) * uint64(extent) / uint64(count)
	end := (uint64(index) + 1) * uint64(extent) / uint64(count)
	at = min(max(at, 0), of-1)
	return uint32(start+uint64(at)*(end-start)/uint64(of)) + 1
}
