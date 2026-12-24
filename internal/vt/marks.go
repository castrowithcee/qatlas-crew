package vt

import (
	"bytes"

	"go.mitchellh.com/libghostty"
)

// Pos is a cell of the active screen and its scrollback. Row 0 is the oldest
// retained line, so rows shift when old lines are dropped. A Pos is only
// valid until the next Write or Resize.
type Pos struct {
	Row, Col int
}

func (p Pos) before(q Pos) bool {
	return p.Row < q.Row || p.Row == q.Row && p.Col < q.Col
}

// marks are the positions that have to follow the text.
type marks struct {
	sel   *selState
	copy  *copyState
	reset bool
}

func (e *Emulator) onReset(*libghostty.Terminal) { e.marks.reset = true }

// feed writes p. A screen switch drops the positions, and one write may switch
// away and back, so while positions exist the screen is checked after every
// escape sequence.
func (e *Emulator) feed(p []byte) {
	if e.marks.sel == nil && e.marks.copy == nil {
		e.term.VTWrite(p)
		e.marks.reset = false
		return
	}
	screen, _ := e.term.ActiveScreen()
	for len(p) > 0 {
		if ground, _ := e.term.VTGround(); ground {
			n := bytes.IndexByte(p, 0x1b)
			if n < 0 {
				n = len(p)
			}
			e.term.VTWrite(p[:n])
			if p = p[n:]; len(p) == 0 {
				break
			}
			e.term.VTWrite(p[:1])
			p = p[1:]
		}
		stop, err := e.term.VTWriteUntil(p, libghostty.TerminalBoundaryGround)
		if err != nil || stop.Consumed == 0 {
			e.term.VTWrite(p)
			break
		}
		p = p[stop.Consumed:]
		if now, _ := e.term.ActiveScreen(); now != screen {
			screen = now
			e.dropPositions()
		}
	}
	if e.marks.reset {
		e.marks.reset = false
		e.dropPositions()
	}
}

// dropPositions clears the selection and forgets the copy cursor, which is
// placed anew on its next use.
func (e *Emulator) dropPositions() {
	e.dropSelection()
	if c := e.marks.copy; c != nil {
		c.cursor.Close()
		c.cursor = nil
		c.dropCurrent()
	}
}

func (e *Emulator) releaseMarks() {
	e.dropPositions()
	e.marks.copy = nil
}

func (e *Emulator) track(p Pos) (*libghostty.TrackedGridRef, error) {
	return e.term.TrackGridRef(screenPoint(p))
}

func screenPoint(p Pos) libghostty.Point {
	return libghostty.Point{Tag: libghostty.PointTagScreen, X: uint16(p.Col), Y: uint32(p.Row)}
}

// tracked returns where a tracked position is now, or false if its line is gone.
func tracked(r *libghostty.TrackedGridRef) (Pos, bool) {
	if r == nil || !r.HasValue() {
		return Pos{}, false
	}
	p, err := r.Point(libghostty.PointTagScreen)
	if err != nil {
		return Pos{}, false
	}
	return Pos{Row: int(p.Y), Col: int(p.X)}, true
}

func (e *Emulator) gridSize() (cols, rows int) {
	c, err := e.term.Cols()
	if err != nil {
		return 0, 0
	}
	r, err := e.term.TotalRows()
	if err != nil {
		return 0, 0
	}
	return int(c), int(r)
}

func (e *Emulator) clamp(p Pos) Pos {
	cols, rows := e.gridSize()
	return Pos{Row: min(max(p.Row, 0), max(rows-1, 0)), Col: min(max(p.Col, 0), max(cols-1, 0))}
}
