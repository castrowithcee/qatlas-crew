package vt

import (
	"errors"

	"go.mitchellh.com/libghostty"
)

// Text returns the active screen as plain text, with history also its
// scrollback before it. With unwrap, wrapped lines are joined. It changes
// neither the viewport nor what Screen reports.
func (e *Emulator) Text(history, unwrap bool) (string, error) {
	return e.text(history, unwrap)
}

// StyledText is Text in the VT format, which holds colors and styles as escape
// sequences, and others such as links.
func (e *Emulator) StyledText(history, unwrap bool) (string, error) {
	return e.text(history, unwrap, libghostty.WithFormatterFormat(libghostty.FormatterFormatVT))
}

func (e *Emulator) text(history, unwrap bool, extra ...libghostty.FormatterOption) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	opts := []libghostty.FormatterOption{
		libghostty.WithFormatterUnwrap(unwrap), libghostty.WithFormatterTrim(true),
	}
	opts = append(opts, extra...)
	if !history {
		sel, err := e.activeArea()
		if err != nil {
			return "", err
		}
		opts = append(opts, libghostty.WithFormatterSelection(sel))
	}
	return e.format(opts...)
}

// activeArea selects the rows of the screen without the scrollback.
func (e *Emulator) activeArea() (*libghostty.Selection, error) {
	cols, total := e.gridSize()
	rows, err := e.term.Rows()
	if err != nil {
		return nil, err
	}
	if cols == 0 || total == 0 {
		return nil, errors.New("vt: empty screen")
	}
	start, err := e.term.GridRef(screenPoint(Pos{Row: max(total-int(rows), 0)}))
	if err != nil {
		return nil, err
	}
	// A GridRef is only valid until the next call into the terminal.
	from := *start
	end, err := e.term.GridRef(screenPoint(Pos{Row: total - 1, Col: cols - 1}))
	if err != nil {
		return nil, err
	}
	return &libghostty.Selection{Start: from, End: *end}, nil
}
