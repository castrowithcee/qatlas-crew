// The word and paragraph motions in this file are adapted from herdr
// (src/pane/terminal.rs and src/copy_mode.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package vt

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// paragraphReach limits how far a paragraph motion looks for a blank row.
const paragraphReach = 1000

// CopyMove moves the copy cursor. It does nothing outside copy mode.
func (e *Emulator) CopyMove(m Motion) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.copyCursor()
	if !ok {
		return
	}
	switch m {
	case MovePageUp, MovePageDown, MoveHalfPageUp, MoveHalfPageDown:
		e.movePage(p, m)
		return
	case MoveParagraphUp:
		p = e.paragraph(p, -1)
	case MoveParagraphDown:
		p = e.paragraph(p, 1)
	case MoveNextWord, MovePrevWord, MoveWordEnd, MoveNextBigWord, MovePrevBigWord, MoveBigWordEnd:
		p = e.wordMotion(p, m)
	default:
		p = e.simpleMotion(p, m)
	}
	e.moveCopy(p)
}

func (e *Emulator) simpleMotion(p Pos, m Motion) Pos {
	switch m {
	case MoveLeft:
		p.Col--
	case MoveRight:
		p.Col++
	case MoveUp:
		p.Row--
	case MoveDown:
		p.Row++
	case MoveLineStart:
		p.Col = 0
	case MoveLineEnd, MoveFirstNonBlank:
		p.Col = e.textCol(p.Row, m == MoveLineEnd)
	case MoveTop:
		p.Row = 0
	case MoveBottom:
		_, p.Row = e.gridSize()
		p.Row--
	}
	return p
}

// textCol returns the column of the first or last character that is no space.
func (e *Emulator) textCol(y int, last bool) int {
	row, err := e.row(y)
	if err != nil {
		return 0
	}
	col := 0
	for _, g := range row.glyphs {
		if strings.TrimSpace(g.text) == "" {
			continue
		}
		col = g.col
		if !last {
			break
		}
	}
	return col
}

// movePage scrolls the viewport along with the cursor.
func (e *Emulator) movePage(p Pos, m Motion) {
	height := e.scroll().Rows
	lines := 1
	switch {
	case height <= 2:
	case m == MoveHalfPageUp || m == MoveHalfPageDown:
		lines = height / 2
	default:
		lines = height - 2
	}
	if m == MovePageUp || m == MoveHalfPageUp {
		lines = -lines
	}
	_ = e.term.ScrollViewportDelta(lines)
	p.Row += lines
	e.moveCopy(p)
}

// paragraph finds the next blank row in direction dir and keeps the column.
func (e *Emulator) paragraph(p Pos, dir int) Pos {
	_, total := e.gridSize()
	for i := 1; i < paragraphReach; i++ {
		y := p.Row + i*dir
		if y < 0 || y >= total {
			break
		}
		row, err := e.row(y)
		if err != nil {
			break
		}
		if blankRow(row) {
			return Pos{y, p.Col}
		}
	}
	return p
}

func blankRow(row textRow) bool {
	for _, g := range row.glyphs {
		if strings.TrimSpace(g.text) != "" {
			return false
		}
	}
	return true
}

type class int

const (
	classSpace class = iota
	classSeparator
	classWord
)

// atom is a glyph or the end of a line, which counts as space.
type atom struct {
	row, i int
}

// walker steps through the atoms of the screen, reading rows as needed.
type walker struct {
	e     *Emulator
	total int
	big   bool
	rows  map[int][]atomInfo
}

type atomInfo struct {
	class      class
	col, width int
	// lineEnd has no cell the cursor could stand on.
	lineEnd bool
}

func (w *walker) row(y int) []atomInfo {
	if a, ok := w.rows[y]; ok {
		return a
	}
	row, err := w.e.row(y)
	if err != nil {
		return nil
	}
	var atoms []atomInfo
	for _, g := range row.glyphs {
		c := w.classOf(g.text)
		// Padding before a wrapped wide character must not split a word.
		if g.spacer && len(atoms) > 0 {
			c = atoms[len(atoms)-1].class
		}
		atoms = append(atoms, atomInfo{class: c, col: g.col, width: g.width})
	}
	if !row.wrapped {
		atoms = append(atoms, atomInfo{lineEnd: true})
	}
	w.rows[y] = atoms
	return atoms
}

func (w *walker) classOf(text string) class {
	r, _ := utf8.DecodeRuneInString(text)
	switch {
	case unicode.IsSpace(r):
		return classSpace
	case !w.big && r < utf8.RuneSelf && strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^`{|}~", r):
		return classSeparator
	}
	return classWord
}

func (w *walker) info(a atom) atomInfo { return w.row(a.row)[a.i] }

func (w *walker) next(a atom) (atom, bool) {
	if a.i+1 < len(w.row(a.row)) {
		return atom{a.row, a.i + 1}, true
	}
	if a.row+1 >= w.total || len(w.row(a.row+1)) == 0 {
		return a, false
	}
	return atom{a.row + 1, 0}, true
}

func (w *walker) prev(a atom) (atom, bool) {
	if a.i > 0 {
		return atom{a.row, a.i - 1}, true
	}
	if a.row == 0 || len(w.row(a.row-1)) == 0 {
		return a, false
	}
	return atom{a.row - 1, len(w.row(a.row-1)) - 1}, true
}

// skipClass steps on while the atom has class c.
func skipClass(w *walker, a atom, ok bool, c class, step func(atom) (atom, bool)) (atom, bool) {
	for ok && w.info(a).class == c {
		a, ok = step(a)
	}
	return a, ok
}

// wordRun steps on as long as the following atom has the class of a.
func wordRun(w *walker, a atom, step func(atom) (atom, bool)) atom {
	for {
		b, ok := step(a)
		if !ok || w.info(b).class != w.info(a).class {
			return a
		}
		a = b
	}
}

func (w *walker) nextStart(a atom) (atom, bool) {
	c := w.info(a).class
	b, ok := w.next(a)
	if c != classSpace {
		b, ok = skipClass(w, b, ok, c, w.next)
	}
	b, ok = skipClass(w, b, ok, classSpace, w.next)
	return b, ok
}

func (w *walker) prevStart(a atom) (atom, bool) {
	b, ok := w.prev(a)
	b, ok = skipClass(w, b, ok, classSpace, w.prev)
	if !ok {
		return a, false
	}
	return wordRun(w, b, w.prev), true
}

func (w *walker) wordEnd(a atom) (atom, bool) {
	b, ok := w.next(a)
	b, ok = skipClass(w, b, ok, classSpace, w.next)
	if !ok {
		return a, false
	}
	return wordRun(w, b, w.next), true
}

// wordMotion returns p if there is no word in that direction.
func (e *Emulator) wordMotion(p Pos, m Motion) Pos {
	_, total := e.gridSize()
	w := &walker{e: e, total: total, rows: map[int][]atomInfo{}}
	w.big = m == MoveNextBigWord || m == MovePrevBigWord || m == MoveBigWordEnd
	a := atom{row: p.Row}
	found := false
	for i, info := range w.row(p.Row) {
		if !info.lineEnd && p.Col >= info.col && p.Col < info.col+info.width {
			a.i, found = i, true
		}
	}
	if !found {
		return p
	}
	var b atom
	var ok bool
	switch m {
	case MoveNextWord, MoveNextBigWord:
		b, ok = w.nextStart(a)
	case MovePrevWord, MovePrevBigWord:
		b, ok = w.prevStart(a)
	default:
		b, ok = w.wordEnd(a)
	}
	if !ok || w.info(b).lineEnd {
		return p
	}
	return Pos{b.row, w.info(b).col}
}
