package vt

import (
	"bytes"
	"errors"
	"slices"
	"strings"

	"go.mitchellh.com/libghostty"
)

// contentsRows is how many rows Contents reads at a time.
const contentsRows = 1000

var (
	// ErrMoved is returned by Contents if the lines were moved while it read
	// them. Another try may work.
	ErrMoved  = errors.New("vt: the lines have moved")
	errClosed = errors.New("vt: the emulator is closed")
)

// Contents returns the main screen and its scrollback for Reprint, also while
// the alternate screen is shown: text with its attributes and colors, without
// modes, links and images. Of more than limit bytes it returns the end. Output
// can go on meanwhile, because the lock is held only for one part at a time.
func (e *Emulator) Contents(limit int) ([]byte, error) {
	snapshot, err := e.behindAlternate()
	if err != nil {
		return nil, err
	}
	if snapshot != nil {
		return mainContents(snapshot, limit)
	}
	r := contentsReader{e: e}
	defer r.close()
	var parts []string
	for size := 0; !r.done && size < limit; {
		part, err := r.next()
		if err != nil {
			return nil, err
		}
		parts, size = append(parts, part), size+len(part)
	}
	slices.Reverse(parts)
	return cleanContents(strings.Join(parts, ""), limit), nil
}

// behindAlternate returns the terminal as a snapshot if it shows the alternate
// screen, else nil: libghostty reads only the screen that is shown.
func (e *Emulator) behindAlternate() ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.term == nil {
		return nil, errClosed
	}
	if !e.alternate() {
		return nil, nil
	}
	if ground, err := e.term.VTGround(); err != nil || !ground {
		return nil, ErrUnfinished
	}
	var b bytes.Buffer
	_, err := e.term.SnapshotWriteTo(&imageStripper{w: &b})
	return b.Bytes(), err
}

func (e *Emulator) alternate() bool {
	screen, err := e.term.ActiveScreen()
	return err == nil && screen == libghostty.ScreenAlternate
}

// mainContents reads the main screen of a snapshot.
func mainContents(snapshot []byte, limit int) ([]byte, error) {
	term, err := decodeSnapshot(snapshot)
	if err != nil {
		return nil, err
	}
	e := &Emulator{term: term}
	defer e.Close()
	term.VTWrite([]byte("\x1b[?1049l"))
	if e.alternate() {
		return nil, errors.New("vt: the main screen cannot be shown")
	}
	return e.Contents(limit)
}

// contentsReader reads from the end to the start: what has scrolled out does
// not change any more, and the screen is read at once.
type contentsReader struct {
	e     *Emulator
	size  libghostty.SizeReportSize
	above *libghostty.TrackedGridRef // the last row that is still to be read
	done  bool
}

func (r *contentsReader) close() {
	r.e.mu.Lock()
	defer r.e.mu.Unlock()
	r.above.Close()
}

// next returns the part before the one it returned last.
func (r *contentsReader) next() (string, error) {
	e := r.e
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.term == nil {
		return "", errClosed
	}
	_, total := e.gridSize()
	first, last := e.activeTop(), total-1
	if r.above == nil {
		r.size = e.size
	} else {
		if e.size != r.size || e.alternate() {
			return "", ErrMoved
		}
		at, ok := tracked(r.above)
		if !ok {
			r.done = true // dropped meanwhile, with all before it
			return "", nil
		}
		first, last = max(at.Row-contentsRows+1, 0), at.Row
	}
	sel, err := e.rowRange(first, last)
	if err != nil {
		return "", err
	}
	part, err := e.format(libghostty.WithFormatterSelection(sel), libghostty.WithFormatterFormat(libghostty.FormatterFormatVT),
		libghostty.WithFormatterExtras(libghostty.FormatterExtrasNone),
		libghostty.WithFormatterUnwrap(true), libghostty.WithFormatterTrim(false)) // trimming drops empty lines at the end
	if err != nil {
		return "", err
	}
	if r.above != nil && !e.wraps(last) {
		part += "\r\n"
	}
	return part, r.moveAbove(first)
}

func (r *contentsReader) moveAbove(row int) (err error) {
	switch {
	case row == 0:
		r.done = true
	case r.above == nil:
		r.above, err = r.e.track(Pos{Row: row - 1})
	default:
		err = r.above.Set(r.e.term, screenPoint(Pos{Row: row - 1}))
	}
	return err
}
