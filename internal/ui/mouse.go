package ui

import (
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	// DoubleClickWindow is the longest time between two left clicks that make a double click.
	DoubleClickWindow = 350 * time.Millisecond
	// LongPressDelay is how long the left button must stay down, unmoved, for a long press.
	LongPressDelay = 500 * time.Millisecond
)

// Button is a mouse button. None is a motion or wheel event with no button held.
type Button int

// Mouse buttons.
const (
	None Button = iota
	Left
	Middle
	Right
)

// EventKind is the kind of a raw mouse event.
type EventKind int

// Raw mouse event kinds.
const (
	Press EventKind = iota
	Release
	Motion
	Wheel
)

// Event is one raw mouse event in screen cells. Steps is -1 up or 1 down for Wheel, or left and right if Sideways. A
// Motion with button None is a pointer move with no button held.
type Event struct {
	Kind     EventKind
	Button   Button
	X, Y     int
	Steps    int
	Sideways bool
	Mods     api.Mods
	// Offset is the pixel within the cell, its Cell zero if unknown. Repeat is a
	// motion within the cell of the event before, which only pixels tell apart.
	Offset api.MouseOffset
	Repeat bool
}

// Rect is a block of screen cells.
type Rect struct{ X, Y, Width, Height int }

func (r Rect) contains(x, y int) bool {
	return x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height
}

// Surface is an area that reacts to the mouse. In a list of surfaces a later one lies on top of an earlier one.
// A Passthrough surface hands every event to the program it shows, except a right-button event unless
// PassRight is set and no modifier key is held, or exactly the keys of PassMods are, which the program then
// does not get: that one is a normal click, for the context menu.
type Surface struct {
	ID          string
	Rect        Rect
	Passthrough bool
	PassRight   bool
	PassMods    api.Mods
}

// GestureKind is the kind of a recognised gesture.
type GestureKind int

// Gesture kinds. A surface alone decides what each one does.
const (
	Click GestureKind = iota
	DoubleClick
	LongPress
	Hover
	WheelStep
	DragStart
	DragMove
	DragEnd
	DragCancel
	Forward
)

// Gesture is what the router reports. Surface is the surface the gesture belongs to: for a drag the one where it
// began, for Hover the one now under the pointer, empty where none is. X, Y is the pointer in screen cells and LX, LY
// the same relative to Surface. StartX, StartY is where a drag began and Over the surface under the pointer during
// it. Steps and Sideways are set for WheelStep. Mods are the modifier keys, for a click those of its press. Event is the
// raw event of a Forward, for the program in the surface.
type Gesture struct {
	Kind           GestureKind
	Surface, Over  string
	Button         Button
	X, Y, LX, LY   int
	StartX, StartY int
	Steps          int
	Sideways       bool
	Mods           api.Mods
	Event          Event
	Double         bool // a drag that began with the second press of a double click
}

// clicked reports a click of the left button.
func clicked(g Gesture) bool { return (g.Kind == Click || g.Kind == DoubleClick) && g.Button == Left }

// Origin is where in its surface a gesture began.
func (g Gesture) Origin() (x, y int) {
	switch g.Kind {
	case DragStart, DragMove, DragEnd, DragCancel:
		return g.LX - (g.X - g.StartX), g.LY - (g.Y - g.StartY)
	}
	return g.LX, g.LY
}
