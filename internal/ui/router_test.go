package ui

import (
	"reflect"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

var (
	tabs  = Surface{ID: "tabs", Rect: Rect{0, 0, 40, 2}}
	body  = Surface{ID: "body", Rect: Rect{0, 2, 40, 20}}
	pane  = Surface{ID: "pane", Rect: Rect{10, 5, 20, 10}, Passthrough: true}
	popup = Surface{ID: "popup", Rect: Rect{12, 6, 5, 3}}
)

func setup(s ...Surface) (*Router, *clock) {
	c := &clock{t: time.Unix(1000, 0)}
	r := NewRouter(c.now)
	r.SetSurfaces(s)
	return r, c
}

func ev(k EventKind, b Button, x, y int) Event { return Event{Kind: k, Button: b, X: x, Y: y} }

func feed(r *Router, evs ...Event) []Gesture {
	var out []Gesture
	for _, e := range evs {
		out = append(out, r.Handle(e)...)
	}
	return out
}

func kinds(gs []Gesture) []GestureKind {
	var k []GestureKind
	for _, g := range gs {
		k = append(k, g.Kind)
	}
	return k
}

func want(t *testing.T, gs []Gesture, k ...GestureKind) {
	t.Helper()
	if !reflect.DeepEqual(kinds(gs), k) {
		t.Fatalf("gestures %v, want %v", kinds(gs), k)
	}
}

func TestTopSurfaceWins(t *testing.T) {
	r, _ := setup(body, tabs, Surface{ID: "over", Rect: Rect{0, 0, 5, 5}})
	gs := feed(r, ev(Press, Left, 1, 1), ev(Release, Left, 1, 1))
	want(t, gs, Click)
	if gs[0].Surface != "over" {
		t.Fatalf("surface %q", gs[0].Surface)
	}
	gs = feed(r, ev(Press, Left, 20, 1), ev(Release, Left, 20, 1))
	if gs[0].Surface != "tabs" || gs[0].LX != 20 {
		t.Fatalf("got %+v", gs[0])
	}
}

func TestClickButtons(t *testing.T) {
	r, _ := setup(body)
	for _, b := range []Button{Left, Middle, Right} {
		gs := feed(r, ev(Press, b, 3, 3), ev(Release, b, 3, 3))
		want(t, gs, Click)
		if gs[0].Button != b {
			t.Fatalf("button %v", gs[0].Button)
		}
	}
}

func TestPressOutsideSurfaceDoesNothing(t *testing.T) {
	r, _ := setup(tabs)
	want(t, feed(r, ev(Press, Left, 3, 9), ev(Release, Left, 3, 9)))
}

func TestDoubleClick(t *testing.T) {
	r, c := setup(body)
	click := func() []Gesture { return feed(r, ev(Press, Left, 3, 3), ev(Release, Left, 3, 3)) }
	want(t, click(), Click)
	c.advance(DoubleClickWindow)
	want(t, click(), DoubleClick)
	c.advance(time.Millisecond)
	want(t, click(), Click) // a third click starts again
}

func TestDoubleClickWindowExpires(t *testing.T) {
	r, c := setup(body)
	click := func(x int) []Gesture { return feed(r, ev(Press, Left, x, 3), ev(Release, Left, x, 3)) }
	want(t, click(3), Click)
	c.advance(DoubleClickWindow + time.Millisecond)
	want(t, click(3), Click)
	c.advance(time.Millisecond)
	want(t, click(4), Click) // another cell
}

func TestLongPress(t *testing.T) {
	r, c := setup(body)
	feed(r, ev(Press, Left, 3, 3))
	c.advance(LongPressDelay - time.Millisecond)
	want(t, r.Tick())
	c.advance(time.Millisecond)
	gs := r.Tick()
	want(t, gs, LongPress)
	want(t, r.Tick())                         // only once
	want(t, feed(r, ev(Release, Left, 3, 3))) // no click
}

func TestLongPressNotForRightOrAfterDrag(t *testing.T) {
	r, c := setup(body)
	feed(r, ev(Press, Right, 3, 3))
	c.advance(time.Second)
	want(t, r.Tick())
	feed(r, ev(Release, Right, 3, 3), ev(Press, Left, 3, 3), ev(Motion, Left, 4, 3))
	c.advance(time.Second)
	want(t, r.Tick())
}

func TestLongPressMissingRelease(t *testing.T) {
	r, c := setup(body)
	feed(r, ev(Press, Left, 3, 3))
	c.advance(LongPressDelay)
	want(t, r.Tick(), LongPress)
	// release lost: the next press starts clean and yields its own click
	want(t, feed(r, ev(Press, Left, 8, 8), ev(Release, Left, 8, 8)), Click)
}

func TestHover(t *testing.T) {
	r, _ := setup(tabs, body)
	gs := feed(r, ev(Motion, None, 1, 1), ev(Motion, None, 2, 1), ev(Motion, None, 2, 5))
	want(t, gs, Hover, Hover)
	if gs[0].Surface != "tabs" || gs[1].Surface != "body" {
		t.Fatalf("got %+v", gs)
	}
	want(t, feed(r, ev(Motion, None, 2, 30)), Hover)
	gs = r.Leave()
	if len(gs) != 0 {
		t.Fatalf("hover already cleared, got %v", kinds(gs))
	}
	feed(r, ev(Motion, None, 2, 1))
	gs = r.Leave()
	want(t, gs, Hover)
	if gs[0].Surface != "" {
		t.Fatal("leave must clear hover")
	}
}

func TestWheel(t *testing.T) {
	r, _ := setup(tabs, body)
	gs := feed(r, Event{Kind: Wheel, X: 1, Y: 1, Steps: -1})
	want(t, gs, WheelStep)
	if gs[0].Surface != "tabs" || gs[0].Steps != -1 {
		t.Fatalf("got %+v", gs[0])
	}
	want(t, feed(r, Event{Kind: Wheel, X: 1, Y: 30, Steps: 1}))
}

func TestDragLifecycle(t *testing.T) {
	r, _ := setup(tabs, body)
	gs := feed(r, ev(Press, Left, 3, 1), ev(Motion, Left, 3, 1), ev(Motion, Left, 4, 1), ev(Motion, Left, 4, 4), ev(Release, Left, 4, 4))
	want(t, gs, DragStart, DragMove, DragEnd)
	end := gs[2]
	if end.Surface != "tabs" || end.Over != "body" || end.StartX != 3 || end.StartY != 1 || end.X != 4 || end.Y != 4 {
		t.Fatalf("got %+v", end)
	}
}

func TestDragReleaseIsNoClick(t *testing.T) {
	r, _ := setup(body)
	gs := feed(r, ev(Press, Left, 3, 3), ev(Motion, Left, 4, 3), ev(Motion, Left, 3, 3), ev(Release, Left, 3, 3))
	want(t, gs, DragStart, DragMove, DragEnd)
}

func TestDragCancel(t *testing.T) {
	r, _ := setup(body)
	feed(r, ev(Press, Left, 3, 3), ev(Motion, Left, 4, 3))
	want(t, r.Cancel(), DragCancel)
	want(t, feed(r, ev(Motion, Left, 5, 3), ev(Release, Left, 5, 3))) // nothing, no click
	want(t, r.Cancel())
}

func TestCancelBeforeMoveDropsClick(t *testing.T) {
	r, _ := setup(body)
	feed(r, ev(Press, Left, 3, 3))
	want(t, r.Cancel())
	want(t, feed(r, ev(Release, Left, 3, 3)))
}

func TestPointerLeavesWindowDuringDrag(t *testing.T) {
	r, _ := setup(body)
	feed(r, ev(Press, Left, 3, 3), ev(Motion, Left, 4, 3))
	want(t, r.Leave(), DragCancel)
	// the release never arrives: no drag hangs and the next press is fresh
	want(t, feed(r, ev(Motion, Left, 6, 3)))
	want(t, feed(r, ev(Press, Left, 3, 3), ev(Release, Left, 3, 3)), Click)
}

func TestLeaveWithPlainPressIsNoClick(t *testing.T) {
	r, _ := setup(body)
	feed(r, ev(Press, Left, 3, 3))
	want(t, r.Leave())
	want(t, feed(r, ev(Release, Left, 3, 3)))
}

func TestDragMissingReleaseEndedByButtonlessMotion(t *testing.T) {
	r, _ := setup(body)
	gs := feed(r, ev(Press, Left, 3, 3), ev(Motion, Left, 4, 3), ev(Motion, None, 9, 9))
	want(t, gs, DragStart, DragCancel, Hover)
}

func TestDragMissingReleaseEndedByNextPress(t *testing.T) {
	r, _ := setup(body)
	gs := feed(r, ev(Press, Left, 3, 3), ev(Motion, Left, 4, 3), ev(Press, Left, 8, 8), ev(Release, Left, 8, 8))
	want(t, gs, DragStart, DragCancel, Click)
}

func TestMissingReleaseCountsAsClickAtNextPress(t *testing.T) {
	r, _ := setup(body)
	gs := feed(r, ev(Press, Left, 3, 3), ev(Press, Right, 8, 8))
	want(t, gs, Click)
	if gs[0].X != 3 {
		t.Fatalf("got %+v", gs[0])
	}
}

func TestStrayReleaseIgnored(t *testing.T) {
	r, _ := setup(body)
	want(t, feed(r, ev(Release, Left, 3, 3)))
}

func TestOnlyPressAndReleaseTerminal(t *testing.T) {
	r, _ := setup(body)
	want(t, feed(r, ev(Press, Left, 3, 3), ev(Release, Left, 9, 50)))
	want(t, feed(r, ev(Press, Left, 3, 3), ev(Release, Left, 3, 3)), Click)
}

func TestDragSurfaceVanishes(t *testing.T) {
	r, _ := setup(tabs, body)
	feed(r, ev(Press, Left, 3, 1), ev(Motion, Left, 4, 1))
	want(t, r.SetSurfaces([]Surface{body}), DragCancel)
	want(t, feed(r, ev(Release, Left, 4, 1)))
}

func TestPassthroughForwardsAll(t *testing.T) {
	r, _ := setup(body, pane)
	gs := feed(r, ev(Press, Left, 12, 7), ev(Motion, Left, 14, 7), ev(Release, Left, 40, 40))
	want(t, gs, Forward, Forward, Forward)
	if gs[0].LX != 2 || gs[0].LY != 2 || gs[0].Event.Kind != Press {
		t.Fatalf("got %+v", gs[0])
	}
	gs = feed(r, ev(Press, Middle, 12, 7), ev(Release, Middle, 12, 7))
	want(t, gs, Forward, Forward)
	want(t, feed(r, Event{Kind: Wheel, X: 12, Y: 7, Steps: 1}), Forward)
	gs = feed(r, ev(Motion, None, 12, 7))
	want(t, gs, Hover, Forward)
}

func TestPassthroughNoLongPressNoDouble(t *testing.T) {
	r, c := setup(pane)
	feed(r, ev(Press, Left, 12, 7))
	c.advance(time.Second)
	want(t, r.Tick())
	feed(r, ev(Release, Left, 12, 7))
	want(t, feed(r, ev(Press, Left, 12, 7), ev(Release, Left, 12, 7)), Forward, Forward)
}

func TestPassthroughRightIsClickUnlessPassRight(t *testing.T) {
	r, _ := setup(pane)
	want(t, feed(r, ev(Press, Right, 12, 7), ev(Release, Right, 12, 7)), Click)
	p := pane
	p.PassRight = true
	r.SetSurfaces([]Surface{p})
	want(t, feed(r, ev(Press, Right, 12, 7), ev(Release, Right, 12, 7)), Forward, Forward)
}

func TestPassthroughLostReleaseIsReleasedForProgram(t *testing.T) {
	r, _ := setup(pane)
	feed(r, ev(Press, Left, 12, 7))
	gs := r.Leave()
	want(t, gs, Forward)
	if gs[0].Event.Kind != Release {
		t.Fatalf("got %+v", gs[0].Event)
	}
}

func TestTopSurfaceOverPassthroughTakesClick(t *testing.T) {
	r, _ := setup(pane, popup)
	want(t, feed(r, ev(Press, Left, 13, 7), ev(Release, Left, 13, 7)), Click)
}
