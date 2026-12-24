package server

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// maxTextLog is how much text of its output a pane keeps for waits.
	maxTextLog = 256 << 10
	// maxGap bounds the spaces or repetitions one sequence stands for.
	maxGap    = 512
	maxParams = 32
)

type parseState uint8

const (
	inText parseState = iota
	inEscape
	inCharset // after ESC and an intermediate byte
	inCSI
	inString // OSC, DCS and the like
	inStringEscape
)

// textLog keeps the end of a program's output as plain text. Cursor movements
// become spaces and line breaks, because full screen programs draw gaps that
// way. Its state lasts across reads.
//
// shortcut: every character counts as one column and the screen size is not
// known, so a jump may give one space or line break too many or too few. Lines
// that are redrawn only partly are what the screen check of a wait is for.
type textLog struct {
	buf   []byte
	start uint64 // position of buf[0] in all text so far
	wiped uint64 // text before it was dropped on purpose, see wipe

	state   parseState
	params  []byte
	partial []byte // an incomplete UTF-8 sequence

	col, row int // as far as known, row from 1, 0 if unknown
	// A break and spaces are written only before the next character, so that
	// cursor movements alone leave no trace.
	brk  bool
	pad  int
	last rune
}

func (l *textLog) end() uint64 { return l.start + uint64(len(l.buf)) }

// since returns the text from pos, which is not before start.
func (l *textLog) since(pos uint64) string {
	return strings.ToValidUTF8(string(l.buf[min(pos, l.end())-l.start:]), "")
}

// wipe forgets the text but not where the output stands, nor an unfinished
// sequence.
func (l *textLog) wipe() {
	l.wiped = l.end()
	l.start, l.buf = l.wiped, l.buf[:0]
	l.brk, l.pad, l.row = false, 0, 0
}

func (l *textLog) write(b []byte) {
	for _, c := range b {
		switch l.state {
		case inText:
			l.text(c)
		case inEscape:
			l.escape(c)
		case inCharset:
			if c >= 0x30 {
				l.state = inText
			}
		case inCSI:
			l.csi(c)
		default:
			l.str(c)
		}
	}
	if drop := len(l.buf) - maxTextLog; drop > maxTextLog/4 {
		for drop < len(l.buf) && !utf8.RuneStart(l.buf[drop]) {
			drop++
		}
		l.start += uint64(drop)
		l.buf = l.buf[:copy(l.buf, l.buf[drop:])]
	}
}

func (l *textLog) text(c byte) {
	if c >= utf8.RuneSelf {
		l.multibyte(c)
		return
	}
	l.partial = l.partial[:0]
	switch {
	case c == 0x1b:
		l.state = inEscape
	case c < 0x20:
		l.control(c)
	case c != 0x7f:
		l.print(rune(c))
	}
}

func (l *textLog) multibyte(c byte) {
	if utf8.RuneStart(c) {
		l.partial = l.partial[:0]
	} else if len(l.partial) == 0 {
		return
	}
	l.partial = append(l.partial, c)
	if !utf8.FullRune(l.partial) {
		return
	}
	if r, n := utf8.DecodeRune(l.partial); (r != utf8.RuneError || n > 1) && !unicode.IsControl(r) {
		l.print(r)
	}
	l.partial = l.partial[:0]
}

func (l *textLog) control(c byte) {
	switch c {
	case '\n', '\v', '\f':
		l.buf = append(l.buf, '\n')
		l.brk, l.pad, l.row = false, 0, 0
	case '\r':
		l.brk, l.pad, l.col = true, 0, 0
	case '\t':
		col := (l.col/8 + 1) * 8
		l.print('\t')
		l.col = col
	case '\b':
		l.col = max(l.col-1, 0)
	}
}

func (l *textLog) print(r rune) {
	if l.brk && len(l.buf) > 0 && l.buf[len(l.buf)-1] != '\n' {
		l.buf = append(l.buf, '\n')
	}
	for range min(l.pad, maxGap) {
		l.buf = append(l.buf, ' ')
	}
	l.brk, l.pad, l.last = false, 0, r
	l.buf = utf8.AppendRune(l.buf, r)
	l.col++
}

// jump moves to another line.
func (l *textLog) jump(col int) {
	col = min(max(col, 0), maxGap)
	l.brk, l.pad, l.col = true, col, col
}

// leaveRow jumps to a line whose number is not known.
func (l *textLog) leaveRow(col int) {
	l.row = 0
	l.jump(col)
}

// column moves within the line. Going back means that text is drawn anew.
func (l *textLog) column(col int) {
	col = min(max(col, 0), maxGap)
	switch {
	case col > l.col:
		l.pad += col - l.col
	case col < l.col:
		l.brk, l.pad = true, col
	}
	l.col = col
}

func (l *textLog) escape(c byte) {
	l.state = inText
	switch {
	case c == '[':
		l.state, l.params = inCSI, l.params[:0]
	case c == ']' || c == 'P' || c == 'X' || c == '^' || c == '_':
		l.state = inString
	case c == 'D' || c == 'M':
		l.leaveRow(l.col)
	case c == 'E' || c == 'c':
		l.leaveRow(0)
	case c == 0x1b:
		l.state = inEscape
	case c >= 0x20 && c <= 0x2f:
		l.state = inCharset
	}
}

// str skips the content of a string sequence.
func (l *textLog) str(c byte) {
	switch {
	case l.state == inStringEscape && c != '\\':
		l.escape(c)
	case l.state == inStringEscape || c == 0x07 || c == 0x18 || c == 0x1a:
		l.state = inText
	case c == 0x1b:
		l.state = inStringEscape
	}
}

func (l *textLog) csi(c byte) {
	switch {
	case c == 0x1b:
		l.state = inEscape
	case c == 0x18 || c == 0x1a:
		l.state = inText
	case c < 0x20:
		l.control(c)
	case c < 0x40:
		if len(l.params) < maxParams {
			l.params = append(l.params, c)
		}
	default:
		l.state = inText
		l.apply(c, string(l.params))
	}
}

func (l *textLog) apply(final byte, params string) {
	if mode, private := strings.CutPrefix(params, "?"); private {
		l.privateMode(final, mode)
		return
	}
	first, second, _ := strings.Cut(params, ";")
	n, m := param(first), param(second)
	switch final {
	case 'C', 'a':
		l.pad, l.col = min(l.pad+n, maxGap), l.col+n
	case 'D':
		l.col = max(l.col-n, 0)
	case 'G', '`':
		l.column(n - 1)
	case 'H', 'f':
		l.position(n, m-1)
	case 'd':
		l.position(n, l.col)
	case 'A', 'B', 'e':
		l.leaveRow(l.col)
	case 'E', 'F':
		l.leaveRow(0)
	case 'b':
		for r := l.last; r != 0 && n > 0; n-- {
			l.print(r)
		}
	}
}

func (l *textLog) privateMode(final byte, mode string) {
	if (final == 'h' || final == 'l') && (mode == "1049" || mode == "1047" || mode == "47") {
		l.leaveRow(0) // another screen
	}
}

func (l *textLog) position(row, col int) {
	if row == l.row {
		l.column(col)
		return
	}
	l.row = row
	l.jump(col)
}

// param reads a number of a sequence: at least 1, at most maxGap.
func param(s string) int {
	n, _ := strconv.Atoi(s)
	return min(max(n, 1), maxGap)
}
