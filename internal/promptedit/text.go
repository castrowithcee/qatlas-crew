package promptedit

import (
	"iter"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/charmbracelet/x/ansi"
)

// maxChunk is the most UTF-16 code units of one paste. Agents show more as a
// placeholder. For the same reason a paste has at most one line break.
const maxChunk = 600

// Clean returns text as it is written into a prompt: line breaks and tabs are
// the only control characters left, so that nothing in it acts as a key or ends
// a paste.
func Clean(text string) string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(text, ""))
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text)
}

// chunks divides text into pastes. It never divides a character, however many
// code points that has.
func chunks(text string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i, line := range strings.Split(text, "\n") {
			var b strings.Builder
			size := 0
			if i > 0 {
				b.WriteByte('\n')
				size++
			}
			for line != "" {
				char, _ := ansi.FirstGraphemeCluster(line, ansi.GraphemeWidth)
				line = line[len(char):]
				n := len(utf16.Encode([]rune(char)))
				if size > 0 && size+n > maxChunk {
					if !yield(b.String()) {
						return
					}
					b.Reset()
					size = 0
				}
				b.WriteString(char)
				size += n
			}
			if size > 0 && !yield(b.String()) {
				return
			}
		}
	}
}

// joint is what lies between two rows.
type joint int

const (
	lineBreak joint = iota
	space
	nothing // one word continues
)

// between tells how the text goes on after a row. The agent breaks a line
// where the next word has no room, and a word only if a whole row has none. A
// line break the user made at such a place looks the same, so any result but
// lineBreak is a guess.
func between(r, next row, columns int) joint {
	if r.codex {
		return codexBetween(r, next, columns)
	}
	switch {
	case r.width == 0 || next.head == 0 || r.width+1+next.head <= columns:
		return lineBreak
	case r.tail+next.head > columns && r.width+next.first > columns:
		return nothing
	}
	return space
}

// mayContinue reports whether a word can go on from r in the next row, also
// where between takes a blank for more likely.
func mayContinue(r, next row, columns int) bool {
	switch between(r, next, columns) {
	case lineBreak:
		return false
	case nothing:
		return true
	}
	return r.codex && r.width+next.fragment > columns && (next.first == 2 || strings.ContainsAny(r.text[len(r.text)-1:], "?!}|"))
}

// Marks in a pattern, for what the screen does not tell between two rows. No
// text has them, see Clean.
const (
	blankOrBreak = '\x00'
	anyJoint     = '\x01' // also that a word continues
)

// pattern returns the text of the rows with a mark at every place that unwrap
// has to guess.
func pattern(rows []row, columns int) string {
	rows, _ = withoutSpare(rows, columns)
	var b strings.Builder
	for i, r := range rows {
		switch {
		case i == 0:
		case between(rows[i-1], r, columns) == lineBreak:
			b.WriteByte('\n')
		case mayContinue(rows[i-1], r, columns):
			b.WriteByte(anyJoint)
		default:
			b.WriteByte(blankOrBreak)
		}
		b.WriteString(r.text)
	}
	return b.String()
}

// unwrap returns the text of the rows, and in how many places a line break of
// the user could have been taken for one of the agent.
func unwrap(rows []row, columns int) (text string, unsure int) {
	rows, unsure = withoutSpare(rows, columns)
	var b strings.Builder
	for i, r := range rows {
		if i > 0 {
			switch between(rows[i-1], r, columns) {
			case lineBreak:
				b.WriteByte('\n')
				unsure--
			case space:
				b.WriteByte(' ')
			}
			unsure++
		}
		b.WriteString(r.text)
	}
	return b.String(), unsure
}

// shows reports whether rows can be what the agent shows for text. Every
// character and line break must be there. Blanks at the end of a row and
// characters without a width cannot be seen and are not compared. A line may
// only go on in the next row where it had to.
func shows(rows []row, text string, columns int) bool {
	return follows(rows, text, columns, func(r, next row, _ bool) bool {
		return between(r, next, columns) != lineBreak
	})
}

// arrived is shows for text just written: a line may go on in the next row
// anywhere, and an empty last row below a full one also stands for a line
// break at the end.
func arrived(rows []row, text string, columns int) bool {
	anywhere := func(row, row, bool) bool { return true }
	if follows(rows, text, columns, anywhere) {
		return true
	}
	n := len(rows)
	rest, ok := strings.CutSuffix(text, "\n")
	return ok && n > 1 && rows[n-1].text == "" && spareRows(rows[n-2], 0, columns) > 0 &&
		follows(rows, rest, columns, anywhere)
}

// matches is shows for a pattern, and stricter: the text must have a blank
// where the agent would not have divided a word.
func matches(rows []row, pattern string, columns int) bool {
	return follows(rows, pattern, columns, func(r, next row, blank bool) bool {
		return between(r, next, columns) != lineBreak && (blank || mayContinue(r, next, columns))
	})
}

// follows compares rows with a text or pattern. goesOn tells whether a line
// may go on in the next row, after a blank or without one. With columns, the
// empty rows that Codex adds below a full one must be there and are no text.
func follows(rows []row, text string, columns int, goesOn func(r, next row, blank bool) bool) bool {
	rest := visible(text)
	for i := 0; i < len(rows); i++ {
		r := rows[i]
		var ok bool
		if rest, ok = consume(rest, visible(r.text)); !ok {
			return false
		}
		blanks := 0
		for len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
			rest, blanks = rest[1:], blanks+1
		}
		if i, ok = skipSpare(rows, i, rest, blanks, columns); !ok {
			return false
		}
		switch {
		case i == len(rows)-1:
		case len(rest) > 0 && mayBreak(rest[0]):
			rest = rest[1:]
		case len(rest) == 0 || !goesOn(r, rows[i+1], blanks > 0):
			return false
		}
	}
	return len(rest) == 0
}

// skipSpare returns the last of the empty rows that belong to row i if its line
// ends there. rest is the text after it and so many blanks.
func skipSpare(rows []row, i int, rest []rune, blanks, columns int) (last int, ok bool) {
	spare := spareRows(rows[i], blanks, columns)
	switch {
	case spare == 0:
		return i, true
	case len(rest) == 0 || rest[0] == '\n':
	case mayBreak(rest[0]) && i+1 < len(rows) && rows[i+1].text == "": // only a line break looks so
	default:
		return i, true
	}
	last = i + spare
	return last, last < len(rows) && !slices.ContainsFunc(rows[i+1:last+1], func(r row) bool { return r.text != "" })
}

// mayBreak reports whether r in a text or pattern can be a line break.
func mayBreak(r rune) bool { return r == '\n' || r == blankOrBreak || r == anyJoint }

// consume removes a row from the start of text. The agent may show a tab as
// any number of blanks, and a letter with separate accents as one character.
func consume(text, row []rune) ([]rune, bool) {
	for len(row) > 0 {
		if len(text) == 0 {
			return nil, false
		}
		accents := 1
		for accents < len(text) && unicode.Is(unicode.Mn, text[accents]) {
			accents++
		}
		switch {
		case text[0] == blankOrBreak && row[0] != ' ':
			return nil, false
		case stretches(text[0]):
			for len(row) > 0 && row[0] == ' ' {
				row = row[1:]
			}
			text = text[1:]
		case text[0] == row[0]:
			text, row = text[1:], row[1:]
		case accents > 1 && row[0] >= 0x80 && unicode.IsLetter(row[0]):
			text, row = text[accents:], row[1:]
		default:
			return nil, false
		}
	}
	return text, true
}

// stretches reports whether the screen may show any number of blanks for r.
func stretches(r rune) bool { return r == '\t' || r == blankOrBreak || r == anyJoint }

// visible drops characters without a width that terminals or agents may lose.
func visible(s string) []rune {
	return []rune(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Variation_Selector, r) {
			return -1
		}
		if r == '\u00a0' {
			return ' '
		}
		return r
	}, s))
}

// mayEnd reports whether text can end with the rows. It looks only at what
// every agent and terminal shows the same way, to see that all of a text has
// arrived.
func mayEnd(text string, rows []row) bool {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(r.text)
	}
	all, end := plain(text), plain(b.String())
	return strings.HasSuffix(all, end) && (end != "" || all == "")
}

// plain returns the visible ASCII characters without an accent.
func plain(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if r > ' ' && r < 0x7f && (i == len(runes)-1 || !unicode.Is(unicode.Mn, runes[i+1])) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
