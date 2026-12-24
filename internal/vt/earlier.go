package vt

import (
	"strings"

	"go.mitchellh.com/libghostty"
)

// earlierRowsKept is how many rows of what was reprinted are remembered. More
// can only come into view on a screen that is even higher.
const earlierRowsKept = 1000

// earlier is what Reprint has put before the output of the program.
type earlier struct {
	end  *libghostty.TrackedGridRef // where that output begins
	text string                     // the rows before it
}

// Reprint puts what Contents returned into a new emulator, before anything the
// program prints. contents is not trusted: only text, attributes and colors of
// it count, and nothing of it becomes an event or a reply. The program begins in
// the line after it or, with out, on an empty screen with all of it scrolled
// out.
func (e *Emulator) Reprint(contents []byte, limit int, out bool) {
	text := cleanContents(string(contents), limit)
	if len(text) == 0 {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	text = append(text, "\r\n"...)
	if out {
		text = append(text, strings.Repeat("\r\n", int(e.size.Rows)-1)+"\x1b[H"...)
	}
	e.term.VTWrite(text)
	e.take()
	y, err := e.term.CursorY()
	if err != nil {
		return
	}
	row := e.activeTop() + int(y)
	before, err := e.textOfRows(max(row-earlierRowsKept, 0), row-1, true)
	if err == nil {
		e.markEarlier(row, before)
	}
}

// markEarlier notes that text is what stands before row.
func (e *Emulator) markEarlier(row int, text string) {
	if row <= 0 || e.alternate() {
		return
	}
	if end, err := e.track(Pos{Row: row}); err == nil {
		e.dropEarlier()
		e.earlier = &earlier{end: end, text: text}
	}
}

func (e *Emulator) dropEarlier() {
	if e.earlier != nil {
		e.earlier.end.Close()
		e.earlier = nil
	}
}

// watchEarlier drops the mark when the program has moved above it: whatever it
// draws there may look like what was there before.
func (e *Emulator) watchEarlier() {
	if e.earlier == nil || e.alternate() {
		return
	}
	at, err := e.earlier.end.Point(libghostty.PointTagActive)
	if err != nil {
		return // scrolled out
	}
	if y, err := e.term.CursorY(); err == nil && uint32(y) < at.Y {
		e.dropEarlier()
	}
}

// earlierMark returns the text and the number of rows after it. It is empty on
// the alternate screen, which hides where the text is.
func (e *Emulator) earlierMark() (string, int) {
	if e.earlier == nil || e.alternate() {
		return "", 0
	}
	at, ok := tracked(e.earlier.end)
	if !ok {
		return "", 0
	}
	_, total := e.gridSize()
	return e.earlier.text, total - at.Row
}

// EarlierRows returns how many rows at the top of the active screen still show
// what Reprint has put there. As soon as the program changes one of them, all
// count as its own.
func (e *Emulator) EarlierRows() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.earlierRows()
}

func (e *Emulator) earlierRows() int {
	if e.earlier == nil || e.alternate() {
		return 0
	}
	at, ok := tracked(e.earlier.end)
	if !ok {
		e.dropEarlier()
		return 0
	}
	top := e.activeTop()
	if at.Row <= top {
		return 0
	}
	now, err := e.textOfRows(top, at.Row-1, true)
	last, lastErr := e.textOfRows(at.Row-1, at.Row-1, true)
	known := strings.HasSuffix(e.earlier.text, now) || strings.HasSuffix(now, e.earlier.text)
	// The text ends in the last of its rows, also after a program has cleared
	// the screen and printed a line that was there before.
	if err != nil || lastErr != nil || !known || now != "" && last == "" {
		e.dropEarlier()
		return 0
	}
	return at.Row - top
}
