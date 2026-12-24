package server

import (
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// escapeSequence matches any escape sequence, also an unfinished one.
var escapeSequence = regexp.MustCompile("\x1b(\\[[0-?]*[ -/]*[@-~]?|\\][^\x07\x1b]*(\x07|\x1b\\\\)?|" +
	"[P_^X][^\x1b]*(\x1b\\\\)?|[ -/]*[0-~]?)")

const styleReset = "\x1b[0m"

// maxStyles bounds the sequences repeated before cut text.
const maxStyles = 32

// styledText is plainText that also keeps the sequences for colors and styles.
func styledText(s string) string {
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	at := 0
	for _, m := range escapeSequence.FindAllStringIndex(s, -1) {
		b.WriteString(dropControls(s[at:m[0]]))
		if seq := s[m[0]:m[1]]; api.StyleSequence.FindString(seq) == seq {
			b.WriteString(seq)
		}
		at = m[1]
	}
	b.WriteString(dropControls(s[at:]))
	return strings.TrimRight(b.String(), "\n")
}

// lastStyledText is lastText for text with styles: it starts in the style that
// holds there and ends without one.
func lastStyledText(s string, lines, limit int) (string, bool) {
	out, truncated := lastText(s, lines, limit)
	var open []string
	for _, seq := range api.StyleSequence.FindAllString(s[:len(s)-len(out)], -1) {
		if seq == "\x1b[m" || seq == styleReset || strings.HasPrefix(seq, "\x1b[0;") {
			open = open[:0]
		}
		if seq != "\x1b[m" && seq != styleReset {
			open = append(open, seq)
		}
	}
	out = strings.Join(open[max(len(open)-maxStyles, 0):], "") + out
	if strings.Contains(out, "\x1b") {
		out += styleReset
	}
	return out, truncated
}
