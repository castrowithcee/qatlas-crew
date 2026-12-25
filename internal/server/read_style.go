package server

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// escapeSequence matches any escape sequence, also an unfinished one.
var escapeSequence = regexp.MustCompile("\x1b(\\[[0-?]*[ -/]*[@-~]?|\\][^\x07\x1b]*(\x07|\x1b\\\\)?|" +
	"[P_^X][^\x1b]*(\x1b\\\\)?|[ -/]*[0-~]?)")

const styleReset = "\x1b[0m"

// maxStyles bounds the sequences repeated before cut text.
const maxStyles = 32

// libghostty writes cells without text as a move of the cursor. Those with a
// background are erased in it first.
var (
	cursorRight = regexp.MustCompile("^\x1b\\[([0-9]+)C$")
	eraseCells  = regexp.MustCompile("^\x1b\\[[0-9]+X$")
)

// styledText is plainText that also keeps the sequences for colors and styles.
func styledText(s string) string {
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	var open styles
	// What came since the last text, with and without the gaps, which plain
	// text does not have at the end of a line either.
	var gaps, bare string
	text := func(t string) {
		if t = dropControls(t); t == "" {
			return
		}
		if t[0] == '\n' {
			gaps = bare
		}
		b.WriteString(gaps + t)
		gaps, bare = "", ""
	}
	at, erased := 0, false
	for _, m := range escapeSequence.FindAllStringIndex(s, -1) {
		text(s[at:m[0]])
		seq := s[m[0]:m[1]]
		if api.StyleSequence.FindString(seq) == seq {
			open.add(seq)
			gaps += seq
			bare += seq
		} else if n := cursorRight.FindStringSubmatch(seq); n != nil {
			gaps += open.gap(n[1], erased)
		}
		at, erased = m[1], eraseCells.MatchString(seq)
	}
	text(s[at:])
	b.WriteString(bare)
	return strings.TrimRight(b.String(), "\n")
}

// styles are the sequences for styles that hold at a place of a text.
type styles []string

func (o *styles) add(seq string) {
	if seq == "\x1b[m" || seq == styleReset || strings.HasPrefix(seq, "\x1b[0;") {
		*o = (*o)[:0]
	}
	if seq != "\x1b[m" && seq != styleReset {
		*o = append(*o, seq)
	}
}

func (o styles) String() string { return strings.Join(o[max(len(o)-maxStyles, 0):], "") }

// gap is a number of blanks, without the styles that hold unless styled.
func (o styles) gap(count string, styled bool) string {
	n, _ := strconv.Atoi(count)
	blanks := strings.Repeat(" ", n)
	if styled || len(o) == 0 {
		return blanks
	}
	return styleReset + blanks + o.String()
}

// lastStyledText is lastText for text with styles: it starts in the style that
// holds there and ends without one.
func lastStyledText(s string, lines, limit int) (string, bool) {
	out, truncated := lastText(s, lines, limit)
	var open styles
	for _, seq := range api.StyleSequence.FindAllString(s[:len(s)-len(out)], -1) {
		open.add(seq)
	}
	out = open.String() + out
	if strings.Contains(out, "\x1b") {
		out += styleReset
	}
	return out, truncated
}
