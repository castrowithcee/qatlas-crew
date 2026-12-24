package vt

import (
	"bytes"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// maxBlanks is the longest gap one sequence may stand for, maxGap all those
	// in a row.
	maxBlanks, maxGap = 1000, 1 << 16
	// maxAttributes bounds the sequences that add up without a reset.
	maxAttributes = 256
	resetStyle    = "\x1b[0m"
)

// cleanContents reduces terminal output to text, line breaks and sequences for
// attributes and colors. Nothing else gets through, so whatever the output
// holds, printing the result changes no mode and has no effect outside the
// terminal. Every line starts without attributes, and blanks at the end of a
// line are dropped unless they have a color. Of more than limit bytes the last
// lines are kept.
func cleanContents(s string, limit int) []byte {
	var c cleaner
	for len(s) > 0 {
		if len(c.out) > 2*limit {
			c.out = lastLines(c.out, limit)
		}
		if s[0] == 0x1b {
			s = s[c.escape(s):]
			continue
		}
		r, n := utf8.DecodeRuneInString(s)
		s = s[n:]
		switch {
		case r == '\n':
			c.endLine()
			c.out = append(c.out, "\r\n"...)
		case r == ' ':
			c.blank(1)
		case r == kittyPlaceholder: // its marks name a part of an image
			s = strings.TrimLeftFunc(s, unicode.IsMark)
			c.blank(1)
		case r == utf8.RuneError && n == 1 || unicode.IsControl(r):
		default:
			c.style()
			c.out = utf8.AppendRune(c.out, r)
		}
	}
	c.endLine()
	return lastLines(bytes.TrimRight(c.out, "\r\n"), limit)
}

// lastLines cuts b to whole lines of at most limit bytes.
func lastLines(b []byte, limit int) []byte {
	if len(b) <= limit {
		return b
	}
	b = b[len(b)-limit:]
	return bytes.Clone(b[bytes.IndexByte(b, '\n')+1:])
}

type cleaner struct {
	out       []byte
	blanks    int    // without attributes, written only before something else
	want, now string // the attributes asked for and those in force
}

func (c *cleaner) blank(n int) {
	if c.want == "" {
		c.blanks = min(c.blanks+n, maxGap)
		return
	}
	c.style()
	c.out = append(c.out, strings.Repeat(" ", n)...)
}

// style prepares for text with the attributes asked for.
func (c *cleaner) style() {
	if c.blanks > 0 {
		c.set("")
		c.out = append(c.out, strings.Repeat(" ", c.blanks)...)
		c.blanks = 0
	}
	c.set(c.want)
}

func (c *cleaner) set(attributes string) {
	if attributes == c.now {
		return
	}
	if c.now != "" {
		c.out = append(c.out, resetStyle...)
	}
	c.out = append(c.out, attributes...)
	c.now = attributes
}

func (c *cleaner) endLine() {
	c.blanks = 0
	c.set("")
}

// escape takes the sequence that s starts with and returns its length.
func (c *cleaner) escape(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[':
		end := 2
		for end < len(s) && s[end] >= 0x20 && s[end] < 0x40 {
			end++
		}
		if end == len(s) || s[end] < 0x40 || s[end] > 0x7e {
			return end
		}
		c.control(s[end], s[2:end])
		return end + 1
	case ']', 'P', 'X', '^', '_':
		return stringLength(s)
	}
	end := 1
	for end < len(s) && s[end] >= 0x20 && s[end] < 0x30 {
		end++
	}
	return min(end+1, len(s))
}

// stringLength is the length of a sequence with a text of its own, such as a
// title or a link.
func stringLength(s string) int {
	end := strings.IndexAny(s[2:], "\x07\x18\x1a\x1b")
	if end < 0 {
		return len(s)
	}
	end += 2
	if strings.HasPrefix(s[end:], "\x1b\\") {
		return end + 2
	}
	if s[end] == 0x1b {
		return end
	}
	return end + 1
}

func (c *cleaner) control(final byte, params string) {
	switch final {
	case 'm':
		c.attributes(params)
	case 'C': // a gap, or cells that were erased with a color
		n, _ := strconv.Atoi(params)
		c.blank(min(max(n, 1), maxBlanks))
	}
}

func (c *cleaner) attributes(params string) {
	sequence := "\x1b[" + params + "m"
	switch {
	case strings.Trim(params, "0123456789;:") != "": // sets a mode of the keyboard
	case params == "" || params == "0":
		c.want = ""
	case strings.HasPrefix(params, "0;"):
		c.want = sequence[:min(len(sequence), maxAttributes)]
	case len(c.want)+len(sequence) <= maxAttributes:
		c.want += sequence
	}
}
