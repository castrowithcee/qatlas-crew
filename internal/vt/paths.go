package vt

import (
	"strings"
	"unicode/utf8"
)

// maxPathText is how many cells the text of a path may take.
const maxPathText = 1024

// PathText is the text of the visible screen for Candidates, with as much
// around it as a path at its edge can take.
type PathText struct {
	lines      [][]pathCell // wrapped rows are one line
	cols, rows int
}

type pathCell struct {
	text string
	// ch is the first character of text, a space for a cell of a hyperlink:
	// its target says what it means, not its text.
	ch    rune
	at    ViewPos // outside of the screen for what is around it
	width int
	link  string
}

// PathText reads the visible screen.
func (e *Emulator) PathText() (PathText, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	cols, total := e.gridSize()
	s := e.scroll()
	top := s.MaxOffset - s.OffsetFromBottom
	around := maxPathText/max(cols, 1) + 1
	last := min(top+s.Rows+around, total) - 1
	out := PathText{cols: cols, rows: s.Rows}
	var line []pathCell
	for y := max(top-around, 0); y <= last; y++ {
		cells, wrapped, err := e.pathRow(y, y-top, cols)
		if err != nil {
			return PathText{}, err
		}
		line = append(line, cells...)
		if !wrapped || y == last {
			out.lines = append(out.lines, line)
			line = nil
		}
	}
	return out, nil
}

// pathRow reads row y, which is row at of the visible screen.
func (e *Emulator) pathRow(y, at, cols int) (cells []pathCell, wrapped bool, err error) {
	ref, err := e.term.GridRef(screenPoint(Pos{Row: y}))
	if err != nil {
		return nil, false, err
	}
	row, err := ref.Row()
	if err != nil {
		return nil, false, err
	}
	linked, err := row.Hyperlink()
	if err != nil {
		return nil, false, err
	}
	if wrapped, err = row.Wrap(); err != nil {
		return nil, false, err
	}
	if !linked {
		// Reading cell by cell takes far longer than all of this.
		text, err := e.textOfRows(y, y, false)
		if err != nil {
			return nil, false, err
		}
		// A wrapped row that is not full ends in the padding before a wide character.
		if cells, ok := asciiCells(text, cols, at); ok && (!wrapped || len(text) == cols) {
			return cells, wrapped, nil
		}
	}
	full, err := e.row(y)
	if err != nil {
		return nil, false, err
	}
	for _, g := range full.glyphs {
		if g.spacer {
			continue
		}
		ch, _ := utf8.DecodeRuneInString(g.text)
		cells = append(cells, pathCell{text: g.text, ch: ch, at: ViewPos{Col: g.col, Row: at}, width: g.width})
	}
	if linked {
		err = e.readLinks(y, cells)
	}
	return cells, wrapped, err
}

// asciiCells are the cells of a row that holds nothing but printable ASCII, each
// of which takes one.
func asciiCells(text string, cols, row int) ([]pathCell, bool) {
	if len(text) > cols || strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r > '~' }) {
		return nil, false
	}
	text += strings.Repeat(" ", cols-len(text))
	cells := make([]pathCell, cols)
	for i := range cells {
		cells[i] = pathCell{text: text[i : i+1], ch: rune(text[i]), at: ViewPos{Col: i, Row: row}, width: 1}
	}
	return cells, true
}

func (e *Emulator) readLinks(y int, cells []pathCell) error {
	for i := range cells {
		c := &cells[i]
		ref, err := e.term.GridRef(screenPoint(Pos{Row: y, Col: c.at.Col}))
		if err != nil {
			return err
		}
		if c.link, err = ref.HyperlinkURI(); err != nil {
			return err
		}
		if c.link != "" {
			c.ch = ' '
		}
	}
	return nil
}
