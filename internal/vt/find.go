// Highlighting and counting matches follows herdr
// (src/client/shell/composition.rs and copy_mode.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package vt

import (
	"slices"
	"unicode/utf8"

	"go.mitchellh.com/libghostty"
)

// MaxCount is the most matches a search counts.
const MaxCount = 10000

// chunkRows is the number of rows searched under one hold of the lock.
//
// shortcut: a line that wraps over more rows is searched in one hold. Split it
// with an overlap if such lines stall a pane.
var chunkRows = 500

// Hit is the match a search went to. Index counts from 1, oldest first. Total
// stops at MaxCount, More says that there are further ones.
type Hit struct {
	Match
	Index, Total int
	More         bool
}

// scan calls emit with every match of needle up to the row that is last when it
// starts, oldest first, until emit returns false. The lock is held for a chunk
// of rows at a time, so output and input go on meanwhile. Rows are those of the
// start: the caller subtracts what was dropped since, which is how far end, the
// line at endAt then, has moved up. A changed screen or width starts over,
// calling begin again. alive is asked under the lock whether to go on.
func (e *Emulator) scan(needle string, alive func() bool, begin func(), emit func(Match) bool,
) (end *libghostty.TrackedGridRef, endAt int, ok bool) {
	m := newMatcher(needle)
	if needle == "" {
		return nil, 0, false
	}
	for range 3 {
		s := historyScan{matcher: m}
		if !e.scanStart(&s, alive, begin) {
			return nil, 0, false
		}
		for !s.done && !s.stale {
			matches := e.scanChunk(&s, alive)
			for _, found := range matches {
				if !emit(found) {
					s.done = true
					break
				}
			}
		}
		if s.done {
			return s.end, s.endAt, true
		}
		e.mu.Lock()
		s.end.Close()
		e.mu.Unlock()
	}
	return nil, 0, false
}

type historyScan struct {
	matcher
	end         *libghostty.TrackedGridRef
	endAt, next int
	cols        int
	screen      libghostty.TerminalScreen
	done, stale bool
}

func (e *Emulator) scanStart(s *historyScan, alive func() bool, begin func()) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.term == nil || !alive() {
		return false
	}
	var total int
	s.cols, total = e.gridSize()
	s.endAt = max(total-1, 0)
	var err error
	if s.end, err = e.track(Pos{Row: s.endAt}); err != nil {
		return false
	}
	s.screen, _ = e.term.ActiveScreen()
	begin()
	return true
}

// scanChunk returns the matches of the next rows, in the rows of the start.
func (e *Emulator) scanChunk(s *historyScan, alive func() bool) []Match {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.term == nil || !alive() {
		s.stale = true
		return nil
	}
	end, held := tracked(s.end)
	cols, _ := e.gridSize()
	if screen, _ := e.term.ActiveScreen(); !held || cols != s.cols || screen != s.screen {
		s.stale = true
		return nil
	}
	dropped := s.endAt - end.Row
	first := max(s.next-dropped, 0)
	if first > end.Row {
		s.done = true
		return nil
	}
	last := min(first+chunkRows-1, end.Row)
	for last < end.Row && e.wraps(last) {
		last++
	}
	matches := e.searchRows(first, last, s.matcher)
	for i := range matches {
		matches[i] = matches[i].up(-dropped)
	}
	s.next = last + 1 + dropped
	return matches
}

// tally picks the match to go to from all of them, seen oldest first.
type tally struct {
	from               Pos
	backward           bool
	first, last, found Match
	total, index       int
	passed             bool
}

// add takes the next match and reports whether more of them matter.
func (t *tally) add(m Match) bool {
	t.total++
	if t.total == 1 {
		t.first = m
	}
	t.last = m
	switch {
	case t.backward && m.End.before(t.from):
		t.found, t.index = m, t.total
	case t.backward:
		t.passed = true
	case t.index == 0 && t.from.before(m.Start):
		t.found, t.index, t.passed = m, t.total, true
	}
	return t.total <= MaxCount || t.index == 0 || !t.passed
}

// hit wraps around at the ends.
func (t *tally) hit() Hit {
	switch {
	case t.index > 0:
	case t.backward:
		t.found, t.index = t.last, t.total
	default:
		t.found, t.index = t.first, 1
	}
	return Hit{t.found, t.index, min(t.total, MaxCount), t.total > MaxCount}
}

// CopySearch moves the cursor to the next match after it, or before it if
// backward, wrapping around at the ends. The matches stay marked on the screen
// until ClearCopySearch. It reports false without a match.
func (e *Emulator) CopySearch(needle string, backward bool) (Hit, bool) {
	return e.PrepareCopySearch(needle, backward)()
}

// PrepareCopySearch is CopySearch in two steps, for running the search beside
// other work: the returned function searches, and finds nothing if the search
// was cleared or copy mode left after this call.
func (e *Emulator) PrepareCopySearch(needle string, backward bool) func() (Hit, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.marks.copy
	if c == nil || needle == "" {
		return func() (Hit, bool) { return Hit{}, false }
	}
	ticket := c.cleared
	alive := func() bool { return e.marks.copy == c && c.cleared == ticket }
	return func() (Hit, bool) {
		// One after the other, so that each starts where the one before went.
		e.finding.Lock()
		defer e.finding.Unlock()
		return e.copyFind(needle, backward, alive)
	}
}

func (e *Emulator) copyFind(needle string, backward bool, alive func() bool) (Hit, bool) {
	var t tally
	var from *libghostty.TrackedGridRef
	defer func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		from.Close()
	}()
	begin := func() {
		at, _ := e.copyCursor()
		t = tally{from: at, backward: backward}
		from.Close()
		from, _ = e.track(at)
		if c := e.marks.copy; c.needle != needle {
			c.needle = needle
			c.dropCurrent()
		}
	}
	end, endAt, ok := e.scan(needle, alive, begin, t.add)
	if !ok {
		return Hit{}, false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	defer end.Close()
	// Asked first: a reference must not be read once its terminal is gone.
	if !alive() {
		return Hit{}, false
	}
	at, held := tracked(end)
	if !held {
		return Hit{}, false
	}
	c := e.marks.copy
	c.dropCurrent()
	if t.total == 0 {
		return Hit{}, false
	}
	hit := t.hit()
	hit.Match = hit.up(endAt - at.Row)
	// A cursor moved since the start stays where the user put it.
	origin, ok1 := tracked(from)
	if cursor, ok2 := e.copyCursor(); ok1 && ok2 && cursor == origin {
		e.moveCopy(hit.Start)
	}
	c.current, _ = e.track(e.clamp(hit.Start))
	return hit, true
}

// ClearCopySearch ends the search of copy mode and its marks.
func (e *Emulator) ClearCopySearch() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if c := e.marks.copy; c != nil {
		c.needle = ""
		c.cleared++
		c.dropCurrent()
	}
}

func (c *copyState) dropCurrent() {
	c.current.Close()
	c.current = nil
}

// markFound sets AttrFound or AttrCurrent on the matches the screen shows, and
// lists the rows marked now or before as changed.
func (e *Emulator) markFound(s *Screen) {
	var marked []bool
	if c := e.marks.copy; c != nil && c.needle != "" && len(s.Lines) > 0 {
		marked = make([]bool, len(s.Lines))
		scroll := e.scroll()
		top := scroll.MaxOffset - scroll.OffsetFromBottom
		current, held := tracked(c.current)
		for _, m := range e.shownMatches(top, len(s.Lines), c.needle) {
			attr := AttrFound
			if held && m.Start == current {
				attr = AttrCurrent
			}
			mark(s, marked, top, m, attr)
		}
	}
	for y := range s.Lines {
		if (y < len(marked) && marked[y] || y < len(e.marked) && e.marked[y]) && !slices.Contains(s.Dirty, y) {
			s.Dirty = append(s.Dirty, y)
		}
	}
	e.marked = marked
}

// shownMatches are those of the lines on the screen, read a little beyond its
// edges for matches that only partly show.
func (e *Emulator) shownMatches(top, rows int, needle string) []Match {
	cols, total := e.gridSize()
	pad := 2*utf8.RuneCountInString(needle)/max(cols, 1) + 1
	first := top
	for first > max(top-pad, 0) && e.wraps(first-1) {
		first--
	}
	last := min(top+rows, total) - 1
	for limit := min(last+pad, total-1); last < limit && e.wraps(last); {
		last++
	}
	return e.searchRows(first, last, newMatcher(needle))
}

// mark sets attr on the cells of m that the screen with top row top shows.
func mark(s *Screen, marked []bool, top int, m Match, attr Attr) {
	for y := max(m.Start.Row-top, 0); y <= m.End.Row-top && y < len(s.Lines); y++ {
		from, to := 0, len(s.Lines[y])-1
		if y == m.Start.Row-top {
			from = m.Start.Col
		}
		if y == m.End.Row-top {
			to = min(m.End.Col, to)
		}
		for x := from; x <= to; x++ {
			s.Lines[y][x].Attr |= attr
		}
		marked[y] = true
	}
}
