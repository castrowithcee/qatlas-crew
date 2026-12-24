package vt

import (
	"errors"

	"go.mitchellh.com/libghostty"
)

// Text returns the active screen as plain text, with history also its
// scrollback before it. With unwrap, wrapped lines are joined. It changes
// neither the viewport nor what Screen reports.
func (e *Emulator) Text(history, unwrap bool) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	first := 0
	if !history {
		first = e.activeTop()
	}
	return e.rowText(first, unwrap)
}

// NewText is the active screen as Text returns it, unwrapped and without what
// Reprint has put there.
func (e *Emulator) NewText() (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.rowText(e.activeTop()+e.earlierRows(), true)
}

// rowText returns the rows from first to the end.
func (e *Emulator) rowText(first int, unwrap bool) (string, error) {
	_, total := e.gridSize()
	return e.textOfRows(first, total-1, unwrap)
}

func (e *Emulator) textOfRows(first, last int, unwrap bool) (string, error) {
	sel, err := e.rowRange(first, last)
	if err != nil {
		return "", err
	}
	return e.format(libghostty.WithFormatterUnwrap(unwrap), libghostty.WithFormatterTrim(true),
		libghostty.WithFormatterSelection(sel))
}

// activeTop is the first row of the screen, below the scrollback.
func (e *Emulator) activeTop() int {
	_, total := e.gridSize()
	rows, err := e.term.Rows()
	if err != nil {
		return 0
	}
	return max(total-int(rows), 0)
}

// rowRange selects whole rows.
func (e *Emulator) rowRange(first, last int) (*libghostty.Selection, error) {
	cols, total := e.gridSize()
	if cols == 0 || total == 0 {
		return nil, errors.New("vt: empty screen")
	}
	start, err := e.term.GridRef(screenPoint(Pos{Row: first}))
	if err != nil {
		return nil, err
	}
	// A GridRef is only valid until the next call into the terminal.
	from := *start
	end, err := e.term.GridRef(screenPoint(Pos{Row: last, Col: cols - 1}))
	if err != nil {
		return nil, err
	}
	return &libghostty.Selection{Start: from, End: *end}, nil
}
