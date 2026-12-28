package ui

import (
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// held is the button that is down.
type held struct {
	surface  Surface
	button   Button
	mods     api.Mods
	x, y     int
	at       time.Time
	forward  bool // the program in the surface owns it
	dragging bool
	long     bool // long press reported: release is no click
	dead     bool // drag cancelled: ignore everything up to the release
	double   bool // pressed soon after a click at the same place
	// strip are the modifier keys that made the gesture the program's, which it does not get.
	strip api.Mods
}

type lastClick struct {
	surface string
	x, y    int
	at      time.Time
}

// pointed is a cell the pointer was seen on.
type pointed struct {
	x, y  int
	known bool
}

// Router turns raw mouse events into gestures. It is pure logic: the clock is injected and the caller feeds Tick
// regularly so that a long press is found without a further event.
//
// Terminals may deliver only part of the events (a phone, for one): a lost release is made good at the next
// event that shows the button is up (a press, a button-less motion, Leave), a drag then ends in DragCancel and a
// held press that was not yet a long press counts as a click. A terminal with no motion events never drags or hovers.
type Router struct {
	now      func() time.Time
	surfaces []Surface
	hover    string
	pointed  pointed // the cell the pointer was last seen on
	held     *held
	last     *lastClick
}

// NewRouter returns a router that reads time from now.
func NewRouter(now func() time.Time) *Router { return &Router{now: now} }

// SetSurfaces replaces the surfaces of the drawn frame, later ones on top. A drag whose surface is gone is cancelled.
func (r *Router) SetSurfaces(s []Surface) []Gesture {
	r.surfaces = append(r.surfaces[:0:0], s...)
	var out []Gesture
	if h := r.held; h != nil && !r.has(h.surface.ID) {
		r.held = nil
		if h.dragging {
			out = append(out, r.drag(DragCancel, h, h.x, h.y))
		}
	}
	if r.hover != "" && !r.has(r.hover) {
		r.hover = ""
		out = append(out, Gesture{Kind: Hover})
	}
	return out
}

// Handle reads one raw event.
func (r *Router) Handle(ev Event) []Gesture {
	switch ev.Kind {
	case Press:
		return r.onPress(ev)
	case Release:
		return r.onRelease(ev)
	case Motion:
		return r.onMotion(ev)
	case Wheel:
		return r.onWheel(ev)
	}
	return nil
}

// Tick reports a long press once the left button has been down, unmoved, for LongPressDelay.
func (r *Router) Tick() []Gesture {
	h := r.held
	if h == nil || h.forward || h.dragging || h.long || h.dead || h.button != Left || r.now().Sub(h.at) < LongPressDelay {
		return nil
	}
	h.long = true
	return []Gesture{r.gesture(LongPress, h.surface, Event{X: h.x, Y: h.y, Button: Left, Mods: h.mods})}
}

// Cancel abandons a drag begun (Escape): it ends in DragCancel, and the release that follows does nothing.
// A press not yet moved is dropped the same way, without a gesture.
func (r *Router) Cancel() []Gesture {
	h := r.held
	if h == nil || h.forward || h.dead {
		return nil
	}
	h.dead = true
	if h.dragging {
		h.dragging = false
		return []Gesture{r.drag(DragCancel, h, h.x, h.y)}
	}
	return nil
}

// Leave tells the router that the pointer left the window, where no release or motion reaches it any more.
func (r *Router) Leave() []Gesture {
	if h := r.held; h != nil && !h.forward && !h.dragging {
		r.held = nil // a press that was never released is no click
	}
	out := r.abort()
	if r.hover != "" {
		r.hover = ""
		out = append(out, Gesture{Kind: Hover})
	}
	return out
}

func (r *Router) has(id string) bool {
	for _, s := range r.surfaces {
		if s.ID == id {
			return true
		}
	}
	return false
}

func (r *Router) at(x, y int) (Surface, bool) {
	for i := len(r.surfaces) - 1; i >= 0; i-- {
		if r.surfaces[i].Rect.contains(x, y) {
			return r.surfaces[i], true
		}
	}
	return Surface{}, false
}

func (r *Router) gesture(k GestureKind, s Surface, ev Event) Gesture {
	return Gesture{
		Kind: k, Surface: s.ID, Button: ev.Button, Mods: ev.Mods,
		X: ev.X, Y: ev.Y, LX: ev.X - s.Rect.X, LY: ev.Y - s.Rect.Y,
	}
}

func (r *Router) forward(s Surface, ev Event) Gesture {
	g := r.gesture(Forward, s, ev)
	g.Event = ev
	return g
}

func (r *Router) drag(k GestureKind, h *held, x, y int) Gesture {
	g := r.gesture(k, h.surface, Event{X: x, Y: y, Button: h.button, Mods: h.mods})
	g.StartX, g.StartY, g.Double = h.x, h.y, h.double
	if o, ok := r.at(x, y); ok {
		g.Over = o.ID
	}
	return g
}

// takes reports a press that belongs to the program of the surface.
func takes(s Surface, ev Event) bool {
	return s.Passthrough && (ev.Button != Right || s.PassRight && ev.Mods == 0 || s.PassMods != 0 && ev.Mods == s.PassMods)
}

// passes reports a press at ev that the program there takes.
func (r *Router) passes(ev Event) bool {
	s, ok := r.at(ev.X, ev.Y)
	return ok && takes(s, ev)
}

// toProgram forwards an event of the gesture of h.
func (r *Router) toProgram(h *held, ev Event) Gesture {
	ev.Mods &^= h.strip
	return r.forward(h.surface, ev)
}

// abort resolves a held button whose release never came.
func (r *Router) abort() []Gesture {
	h := r.held
	r.held = nil
	switch {
	case h == nil || h.dead:
		return nil
	case h.forward:
		return []Gesture{r.toProgram(h, Event{Kind: Release, Button: h.button, X: h.x, Y: h.y, Mods: h.mods})}
	case h.dragging:
		return []Gesture{r.drag(DragCancel, h, h.x, h.y)}
	case h.long:
		return nil
	}
	return r.click(h, h.x, h.y)
}

// again reports a place that was clicked a moment ago.
func (r *Router) again(s Surface, x, y int) bool {
	l := r.last
	return l != nil && l.surface == s.ID && l.x == x && l.y == y && r.now().Sub(l.at) <= DoubleClickWindow
}

// click is a Click, or the DoubleClick that a second left click close to the first makes.
func (r *Router) click(h *held, x, y int) []Gesture {
	s := h.surface
	ev := Event{Button: h.button, X: x, Y: y, Mods: h.mods}
	now := r.now()
	if h.button != Left {
		return []Gesture{r.gesture(Click, s, ev)}
	}
	if r.again(s, x, y) {
		r.last = nil
		return []Gesture{r.gesture(DoubleClick, s, ev)}
	}
	r.last = &lastClick{surface: s.ID, x: x, y: y, at: now}
	return []Gesture{r.gesture(Click, s, ev)}
}

func (r *Router) onPress(ev Event) []Gesture {
	out := r.abort()
	s, ok := r.at(ev.X, ev.Y)
	if !ok {
		return out
	}
	h := &held{surface: s, button: ev.Button, mods: ev.Mods, x: ev.X, y: ev.Y, at: r.now()}
	h.double = ev.Button == Left && r.again(s, ev.X, ev.Y)
	r.held = h
	if takes(s, ev) {
		h.forward = true
		if ev.Button == Right && s.PassMods != 0 && ev.Mods == s.PassMods {
			h.strip = s.PassMods
		}
		out = append(out, r.toProgram(h, ev))
	}
	return out
}

func (r *Router) onRelease(ev Event) []Gesture {
	h := r.held
	r.held = nil
	switch {
	case h == nil || h.dead || h.long:
		return nil
	case h.forward:
		return []Gesture{r.toProgram(h, ev)}
	case h.dragging:
		return []Gesture{r.drag(DragEnd, h, ev.X, ev.Y)}
	}
	if s, ok := r.at(ev.X, ev.Y); !ok || s.ID != h.surface.ID {
		return nil
	}
	return r.click(h, ev.X, ev.Y)
}

func (r *Router) onMotion(ev Event) []Gesture {
	h := r.held
	if h == nil && ev.Button != None {
		return nil // a drag whose press was lost or dropped
	}
	if h == nil || ev.Button == None {
		out := r.abort()
		return append(out, r.onHover(ev)...)
	}
	switch {
	case h.dead || h.long || h.button != Left && !h.forward:
		return nil
	case h.forward:
		h.x, h.y = ev.X, ev.Y // where a release would be made up
		return []Gesture{r.toProgram(h, ev)}
	case h.dragging:
		if ev.Repeat {
			return nil
		}
		return []Gesture{r.drag(DragMove, h, ev.X, ev.Y)}
	case ev.X != h.x || ev.Y != h.y:
		h.dragging, r.last = true, nil
		return []Gesture{r.drag(DragStart, h, ev.X, ev.Y)}
	}
	return nil
}

func (r *Router) onHover(ev Event) []Gesture {
	var out []Gesture
	s, ok := r.at(ev.X, ev.Y)
	// A pointer that stands still hovers nothing new, however the content below it has scrolled.
	still := r.pointed == pointed{ev.X, ev.Y, true} && r.hover != ""
	r.pointed = pointed{ev.X, ev.Y, true}
	if s.ID != r.hover {
		r.hover = s.ID
		if still {
			return out
		}
		out = append(out, Gesture{Kind: Hover, Surface: s.ID, X: ev.X, Y: ev.Y, LX: ev.X - s.Rect.X, LY: ev.Y - s.Rect.Y})
	}
	if ok && s.Passthrough {
		out = append(out, r.forward(s, ev))
	}
	return out
}

func (r *Router) onWheel(ev Event) []Gesture {
	s, ok := r.at(ev.X, ev.Y)
	r.pointed = pointed{ev.X, ev.Y, true}
	if !ok || ev.Steps == 0 {
		return nil
	}
	if s.Passthrough {
		return []Gesture{r.forward(s, ev)}
	}
	g := r.gesture(WheelStep, s, ev)
	g.Steps, g.Sideways = ev.Steps, ev.Sideways
	return []Gesture{g}
}
