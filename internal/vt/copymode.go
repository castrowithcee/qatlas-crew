package vt

import "go.mitchellh.com/libghostty"

// Motion moves the copy cursor.
type Motion int

// Motions.
const (
	MoveLeft Motion = iota + 1
	MoveRight
	MoveUp
	MoveDown
	MoveLineStart
	MoveLineEnd
	MoveFirstNonBlank
	MovePageUp
	MovePageDown
	MoveHalfPageUp
	MoveHalfPageDown
	MoveTop
	MoveBottom
	MoveParagraphUp
	MoveParagraphDown
	MoveNextWord
	MovePrevWord
	MoveWordEnd
	MoveNextBigWord
	MovePrevBigWord
	MoveBigWordEnd
)

type copyState struct {
	// cursor is nil after a screen switch until it is used again.
	cursor *libghostty.TrackedGridRef
	// entry is the scroll offset to restore.
	entry int
}

// CopyStart enters copy mode with the cursor on the terminal cursor, or at the
// bottom left if that is out of view. The program keeps running.
func (e *Emulator) CopyStart() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.marks.copy == nil {
		e.marks.copy = &copyState{entry: e.scroll().OffsetFromBottom}
		e.copyCursor()
	}
}

// CopyStop leaves copy mode, clears the selection and restores the viewport.
func (e *Emulator) CopyStop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if c := e.marks.copy; c != nil {
		entry := c.entry
		e.releaseMarks()
		e.setOffset(entry)
	}
}

// CopyCursor returns the copy cursor, false outside copy mode.
func (e *Emulator) CopyCursor() (Pos, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.copyCursor()
}

func (e *Emulator) copyCursor() (Pos, bool) {
	c := e.marks.copy
	if c == nil {
		return Pos{}, false
	}
	if p, ok := tracked(c.cursor); ok {
		return p, true
	}
	p := e.startPos()
	// A cursor whose line was dropped goes to the oldest line.
	if c.cursor != nil {
		p = Pos{}
	}
	c.cursor.Close()
	var err error
	if c.cursor, err = e.track(p); err != nil {
		c.cursor = nil
		return Pos{}, false
	}
	return p, true
}

func (e *Emulator) startPos() Pos {
	s := e.scroll()
	top := s.MaxOffset - s.OffsetFromBottom
	y, errY := e.term.CursorY()
	x, errX := e.term.CursorX()
	visible, errV := e.term.CursorVisible()
	// The terminal cursor is relative to the last screen of the output.
	if row := s.MaxOffset + int(y); errX == nil && errY == nil && errV == nil && visible && row < top+s.Rows {
		return e.clamp(Pos{row, int(x)})
	}
	return e.clamp(Pos{Row: top + s.Rows - 1})
}

// CopySelect starts a selection at the copy cursor that follows its motions.
func (e *Emulator) CopySelect(kind SelectionKind) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if p, ok := e.copyCursor(); ok && e.selectRange(kind, p, p) == nil && e.marks.sel != nil {
		e.marks.sel.copying = true
	}
}

// moveCopy places the cursor, takes the selection along and scrolls the
// cursor into view.
func (e *Emulator) moveCopy(p Pos) {
	p = e.clamp(p)
	if e.marks.copy.cursor.Set(e.term, screenPoint(p)) != nil {
		return
	}
	if s := e.marks.sel; s != nil && s.copying {
		e.moveHead(p)
	}
	s := e.scroll()
	top := s.MaxOffset - s.OffsetFromBottom
	switch {
	case p.Row < top:
		e.setOffset(s.MaxOffset - p.Row)
	case p.Row >= top+s.Rows:
		e.setOffset(s.MaxOffset - p.Row + s.Rows - 1)
	}
}

// CopySearch moves the cursor to the next match after it, or before it if
// backward, wrapping around at the ends. It reports false without a match.
func (e *Emulator) CopySearch(needle string, backward bool) (Match, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	from, ok := e.copyCursor()
	matches := e.search(needle)
	if !ok || len(matches) == 0 {
		return Match{}, false
	}
	var found Match
	if backward {
		found = matches[len(matches)-1]
		for _, m := range matches {
			if m.End.before(from) {
				found = m
			}
		}
	} else {
		found = matches[0]
		for _, m := range matches {
			if from.before(m.Start) {
				found = m
				break
			}
		}
	}
	e.moveCopy(found.Start)
	return found, true
}
