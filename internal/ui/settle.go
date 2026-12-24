package ui

import (
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// The rules and test cases follow herdr (src/pane/cursor.rs, Apache-2.0).
const (
	cursorSettleWindow = 20 * time.Millisecond
	cursorSettleMax    = 100 * time.Millisecond
)

// cursorSettle holds back a new cursor position until the program leaves it
// there. A move to another row or over more than a couple of columns looks like
// a redraw parking the cursor and waits for the longest time.
type cursorSettle struct {
	settled, candidate           *proto.Cursor
	pendingSince, candidateSince time.Time
	jump                         bool
}

func samePlace(a, b proto.Cursor) bool { return a.X == b.X && a.Y == b.Y }

func isJump(from, to proto.Cursor) bool {
	return from.Y != to.Y || max(from.X, to.X)-min(from.X, to.X) > 2
}

func (s *cursorSettle) hold() time.Duration {
	if s.jump || s.candidate != nil && !s.candidate.Visible {
		return cursorSettleMax
	}
	return cursorSettleWindow
}

// delay is how long until a held position may show, false if none is held.
func (s *cursorSettle) delay() (time.Duration, bool) {
	return s.hold(), s.candidate != nil
}

func (s *cursorSettle) settle(at proto.Cursor) { *s = cursorSettle{settled: &at} }

func (s *cursorSettle) pend(at proto.Cursor, now time.Time) {
	s.candidate, s.pendingSince, s.candidateSince = &at, now, now
}

// observe takes what the program says at now.
func (s *cursorSettle) observe(at proto.Cursor, now time.Time) {
	if s.candidate != nil && s.expire(at, now) {
		return
	}
	if !at.Visible {
		s.observeHidden(at, now)
		return
	}
	if s.candidate != nil && !s.candidate.Visible {
		if s.settled != nil {
			s.settle(*s.settled)
		}
	}
	switch {
	case s.settled == nil || samePlace(*s.settled, at) && s.settled.Visible:
		s.settle(at)
	case s.candidate == nil:
		s.pend(at, now)
		s.jump = isJump(*s.settled, at)
	case now.Sub(s.pendingSince) >= cursorSettleMax:
		s.settle(at)
	default:
		if !samePlace(*s.candidate, at) {
			s.candidateSince, s.jump = now, isJump(*s.settled, at)
		}
		s.candidate = &at
	}
}

// expire ends the hold of the candidate: a return to the settled position or
// its row ends it, else one that has waited long enough settles. It reports
// whether at has been taken.
func (s *cursorSettle) expire(at proto.Cursor, now time.Time) bool {
	candidate := *s.candidate
	expired := now.Sub(s.candidateSince) >= s.hold()
	if settled := s.settled; settled != nil && settled.Visible && at.Visible &&
		(candidate.Visible || !expired) &&
		(samePlace(*settled, at) || candidate.Y != settled.Y && at.Y == settled.Y && !expired) {
		s.settle(at)
		return true
	}
	// Keep an eligible position before a later redraw moves it away.
	if expired {
		s.settle(candidate)
	}
	return false
}

// observeHidden keeps the last visible cell while a program hides a resting
// cursor for a redraw.
func (s *cursorSettle) observeHidden(at proto.Cursor, now time.Time) {
	switch {
	case s.candidate != nil && !s.candidate.Visible && samePlace(*s.candidate, at):
	case s.candidate == nil && s.settled != nil && s.settled.Visible && samePlace(*s.settled, at):
		s.pend(at, now)
	default:
		s.settle(at)
	}
}

// report is what shows for a program that says at. It changes nothing.
func (s *cursorSettle) report(at proto.Cursor, now time.Time) proto.Cursor {
	if s.candidate == nil {
		return at
	}
	out := *s.candidate
	out.Shape, out.Blinking = at.Shape, at.Blinking
	if now.Sub(s.candidateSince) >= s.hold() || now.Sub(s.pendingSince) >= cursorSettleMax {
		out.Visible = out.Visible && at.Visible
		return out
	}
	if s.settled == nil {
		out.Visible = false
		return out
	}
	held := *s.settled
	held.Shape, held.Blinking = at.Shape, at.Blinking
	held.Visible = held.Visible && (at.Visible || !s.candidate.Visible && samePlace(*s.candidate, at))
	return held
}
