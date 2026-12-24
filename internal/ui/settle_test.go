package ui

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// The cursor_settle cases follow herdr (src/pane/cursor.rs, Apache-2.0).

func cur(x, y uint16) proto.Cursor    { return proto.Cursor{X: x, Y: y, Visible: true} }
func hidden(x, y uint16) proto.Cursor { return proto.Cursor{X: x, Y: y} }

var settleStart = time.Unix(1000, 0)

func after(ms int) time.Time { return settleStart.Add(time.Duration(ms) * time.Millisecond) }

// settleRun observes and reports at times in milliseconds.
type settleRun struct {
	t *testing.T
	s cursorSettle
}

func (r *settleRun) observe(ms int, at proto.Cursor) { r.s.observe(at, after(ms)) }

func (r *settleRun) want(ms int, at, want proto.Cursor) {
	r.t.Helper()
	if got := r.s.report(at, after(ms)); got != want {
		r.t.Errorf("at %d ms: %+v, want %+v", ms, got, want)
	}
}

func TestCursorSettleWaitsForTheQuietWindow(t *testing.T) {
	r := &settleRun{t: t}
	r.observe(0, cur(1, 0))
	r.observe(1, cur(20, 5))
	r.want(2, cur(20, 5), cur(1, 0))
	r = &settleRun{t: t}
	r.observe(0, cur(1, 0))
	r.observe(1, cur(2, 0))
	r.want(21, cur(2, 0), cur(2, 0))
	if _, pending := r.s.delay(); !pending {
		t.Error("a report changed the state")
	}
}

func TestCursorSettleKeepsTheCaretDuringARedraw(t *testing.T) {
	caret, repair := cur(2, 12), cur(0, 10)
	for _, next := range []proto.Cursor{cur(3, 12), cur(20, 12), cur(2, 13)} {
		r := &settleRun{t: t}
		r.observe(0, caret)
		r.observe(1, next)
		r.observe(160, repair)
		r.want(161, repair, next)
		r.observe(170, next)
		r.want(171, next, next)
	}
}

func TestCursorSettleRecoversFromALateRestore(t *testing.T) {
	park := cur(0, 7)
	for _, c := range []struct {
		restored proto.Cursor
		first    int
	}{{cur(6, 9), 161}, {cur(7, 9), 71}, {cur(30, 9), 71}} {
		r := &settleRun{t: t}
		r.observe(0, cur(6, 9))
		r.observe(1, park)
		for ms := c.first; ms < c.first+1800; ms += 30 {
			r.observe(ms, c.restored)
			r.want(ms, c.restored, c.restored)
			r.observe(ms+20, park)
		}
	}
}

func TestCursorSettleTypingDoesNotAdoptRedrawPositions(t *testing.T) {
	r := &settleRun{t: t}
	park := cur(0, 37)
	r.observe(0, cur(3, 39))
	r.observe(1, cur(4, 39))
	for step := range 60 {
		at := 11 + step*30
		r.observe(at, park)
		if got := r.s.report(park, after(at)); got.Y != 39 {
			t.Fatalf("step %d: %+v", step, got)
		}
		r.observe(at+10, cur(uint16(6+step*2), 39))
	}
}

func TestCursorSettleWindows(t *testing.T) {
	r := &settleRun{t: t} // a moving candidate restarts the quiet window
	r.observe(0, cur(1, 0))
	r.observe(1, cur(2, 0))
	r.observe(19, cur(3, 0))
	r.want(22, cur(3, 0), cur(1, 0))
	r.want(39, cur(3, 0), cur(3, 0))

	r = &settleRun{t: t} // a repeated one does not
	r.observe(0, cur(1, 0))
	r.observe(1, cur(2, 0))
	r.observe(19, cur(2, 0))
	r.want(21, cur(2, 0), cur(2, 0))

	r = &settleRun{t: t} // changes are capped from the first one
	r.observe(0, cur(1, 0))
	r.observe(1, cur(2, 0))
	for ms := 11; ms <= 91; ms += 10 {
		r.observe(ms, cur(uint16(ms), 0))
	}
	r.observe(101, cur(3, 0))
	if _, pending := r.s.delay(); pending {
		t.Error("still held after the longest time")
	}

	r = &settleRun{t: t} // and capped without another observation
	r.observe(0, cur(0, 0))
	for ms := 1; ms <= 91; ms += 30 {
		r.observe(ms, cur(uint16(ms), 1))
	}
	r.want(101, cur(91, 1), cur(91, 1))

	r = &settleRun{t: t} // a jump to a repeated position does not starve
	r.observe(0, cur(2, 0))
	for _, ms := range []int{1, 31, 61, 91} {
		r.observe(ms, cur(2, 1))
	}
	r.want(101, cur(2, 1), cur(2, 1))
}

func TestCursorSettlePassesTheShapeThrough(t *testing.T) {
	r := &settleRun{t: t}
	bar := cur(2, 0)
	bar.Shape = proto.CursorBar
	r.observe(0, cur(1, 0))
	r.observe(1, bar)
	held := cur(1, 0)
	held.Shape = proto.CursorBar
	r.want(2, bar, held)
	r.want(21, bar, bar)
}

func TestCursorSettleHides(t *testing.T) {
	r := &settleRun{t: t} // a short hide in place does not show
	r.observe(0, cur(1, 0))
	r.observe(1, hidden(1, 0))
	r.want(2, hidden(1, 0), cur(1, 0))
	r.observe(50, hidden(1, 0))
	r.want(90, hidden(1, 0), cur(1, 0))
	r.observe(91, cur(1, 0))
	r.want(92, cur(1, 0), cur(1, 0))

	r = &settleRun{t: t} // a long one does, and the return waits
	r.observe(0, cur(1, 0))
	r.observe(1, hidden(1, 0))
	if wait, _ := r.s.delay(); wait != cursorSettleMax {
		t.Errorf("delay %v", wait)
	}
	r.want(100, hidden(1, 0), cur(1, 0))
	r.want(101, hidden(1, 0), hidden(1, 0))
	r.observe(102, cur(1, 0))
	r.want(103, cur(1, 0), hidden(1, 0))
	r.want(122, cur(1, 0), cur(1, 0))

	r = &settleRun{t: t} // elsewhere it hides at once
	r.observe(0, cur(1, 0))
	r.observe(1, hidden(2, 0))
	r.want(2, hidden(2, 0), hidden(2, 0))
}

func TestCursorSettleDoesNotShowAJumpEarly(t *testing.T) {
	r := &settleRun{t: t}
	caret, park := cur(2, 26), cur(0, 25)
	r.observe(0, caret)
	r.observe(1, park)
	r.want(21, park, caret)
	r.want(70, park, caret)
	r.observe(80, cur(3, 26))
	r.observe(81, cur(4, 26))
	r.want(102, cur(4, 26), cur(4, 26))
}
