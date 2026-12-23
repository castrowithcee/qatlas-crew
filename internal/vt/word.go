// The word rules in this file are adapted from herdr (src/app/actions.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package vt

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type wordCell struct {
	ch         rune
	start, end Pos
}

// SelectWord selects what a double click on at means: a URL, a quoted path or
// a token between delimiters. It follows soft wraps and reports false if at
// holds no word.
func (e *Emulator) SelectWord(at Pos) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.selectWord(at)
}

func (e *Emulator) selectWord(at Pos) bool {
	e.dropSelection()
	from, to, ok := e.wordBounds(e.clamp(at))
	return ok && e.selectRange(SelectChars, from, to) == nil
}

// wordBounds returns the first and last cell of the word at p.
func (e *Emulator) wordBounds(p Pos) (from, to Pos, ok bool) {
	cells, clicked := e.wordLine(p)
	if clicked < 0 {
		return from, to, false
	}
	lo, hi, ok := urlSpan(cells, clicked)
	if !ok {
		lo, hi, ok = quotedPathSpan(cells, clicked)
	}
	if !ok {
		lo, hi, ok = tokenSpan(cells, clicked)
	}
	if !ok {
		return from, to, false
	}
	return cells[lo].start, cells[hi].end, true
}

// wordLine reads the logical line at p and finds the cell that covers p.
func (e *Emulator) wordLine(p Pos) ([]wordCell, int) {
	var cells []wordCell
	clicked := -1
	_, total := e.gridSize()
	for y := e.lineStart(p.Row); y < total; y++ {
		row, err := e.row(y)
		if err != nil {
			return nil, -1
		}
		for _, g := range row.glyphs {
			if g.spacer {
				continue
			}
			if y == p.Row && p.Col >= g.col && p.Col < g.col+g.width {
				clicked = len(cells)
			}
			ch, _ := utf8.DecodeRuneInString(g.text)
			cells = append(cells, wordCell{ch, Pos{y, g.col}, Pos{y, g.col + g.width - 1}})
		}
		if !row.wrapped {
			break
		}
	}
	return cells, clicked
}

func isDelimiter(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("|()[]{},;!（）：、。，", r)
}

func tokenSpan(cells []wordCell, clicked int) (int, int, bool) {
	if isDelimiter(cells[clicked].ch) {
		return 0, 0, false
	}
	lo, hi := clicked, clicked
	for lo > 0 && !isDelimiter(cells[lo-1].ch) {
		lo--
	}
	for hi+1 < len(cells) && !isDelimiter(cells[hi+1].ch) {
		hi++
	}
	lo, hi = trimToken(cells, lo, hi)
	return lo, hi, lo <= clicked && clicked <= hi
}

func trimToken(cells []wordCell, lo, hi int) (int, int) {
	const leading, trailing = "([{<\"'`", ")]}>\"'`.,;:!?"
	for lo <= hi && strings.ContainsRune(leading, cells[lo].ch) {
		lo++
	}
	if lo < hi && cells[hi].ch == '$' && strings.ContainsRune(trailing, cells[hi-1].ch) {
		hi--
	}
	for lo <= hi && strings.ContainsRune(trailing, cells[hi].ch) {
		hi--
	}
	return lo, hi
}

func urlSpan(cells []wordCell, clicked int) (int, int, bool) {
	for lo := 0; lo < len(cells); lo++ {
		if !hasPrefix(cells[lo:], "http://") && !hasPrefix(cells[lo:], "https://") {
			continue
		}
		hi := lo
		for hi+1 < len(cells) && !unicode.IsSpace(cells[hi+1].ch) {
			hi++
		}
		if clicked >= lo && clicked <= hi {
			for hi >= lo && trimsFromURL(cells[lo:hi+1]) {
				hi--
			}
			return lo, hi, clicked <= hi
		}
		lo = hi
	}
	return 0, 0, false
}

// trimsFromURL reports whether the last cell is punctuation around the URL.
// Closing brackets stay if the URL opened them.
func trimsFromURL(url []wordCell) bool {
	last := url[len(url)-1].ch
	open := map[rune]rune{')': '(', ']': '[', '}': '{'}[last]
	if open == 0 {
		return strings.ContainsRune("\"'`.,;:!?", last)
	}
	balance := 0
	for _, c := range url[:len(url)-1] {
		switch c.ch {
		case open:
			balance++
		case last:
			balance--
		}
	}
	return balance <= 0
}

func hasPrefix(cells []wordCell, prefix string) bool {
	for i, r := range prefix {
		if i >= len(cells) || cells[i].ch != r {
			return false
		}
	}
	return true
}

func quotedPathSpan(cells []wordCell, clicked int) (int, int, bool) {
	if strings.ContainsRune("\"'`", cells[clicked].ch) {
		return 0, 0, false
	}
	for _, quote := range "\"'`" {
		open := -1
		for i, c := range cells {
			switch {
			case c.ch != quote || isEscaped(cells, i):
			case open < 0:
				open = i
			case clicked > open && clicked < i && slices.ContainsFunc(cells[open+1:i], isSlash):
				return open + 1, i - 1, true
			default:
				open = -1
			}
		}
	}
	return 0, 0, false
}

func isSlash(c wordCell) bool { return c.ch == '/' }

func isEscaped(cells []wordCell, i int) bool {
	n := 0
	for i > n && cells[i-n-1].ch == '\\' {
		n++
	}
	return n%2 == 1
}
