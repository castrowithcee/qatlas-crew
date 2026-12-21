package agent

import (
	"fmt"
	"strings"
	"unicode"
)

// translation turns a pattern written for the Rust regex crate into one Go's
// regexp/syntax parses with the same meaning. It covers what the rule files
// use: the flags i, m, s, x, \uXXXX and \u{...}, and Unicode \s, \S, \w, \W,
// \d, \D and \p{Alphabetic}. Other constructs pass through unchanged and
// either mean the same in both dialects or fail to compile.
type translation struct {
	src      []rune
	pos      int
	out      strings.Builder
	verbose  []bool // x flag per open group
	inClass  bool
	boundary bool // the pattern uses \b or \B, which Go only knows for ASCII
}

// translatePattern returns the Go pattern and whether it needs the Unicode
// word boundary matcher.
func translatePattern(pattern string) (string, bool, error) {
	t := &translation{src: []rune(pattern), verbose: []bool{false}}
	for t.pos < len(t.src) {
		if err := t.step(); err != nil {
			return "", false, err
		}
	}
	if t.inClass || len(t.verbose) != 1 {
		return "", false, fmt.Errorf("unclosed group or class")
	}
	return t.out.String(), t.boundary, nil
}

func (t *translation) peek(n int) rune {
	if t.pos+n < len(t.src) {
		return t.src[t.pos+n]
	}
	return -1
}

func (t *translation) step() error {
	c := t.src[t.pos]
	if t.verbose[len(t.verbose)-1] && t.skipVerbose(c) {
		return nil
	}
	switch {
	case c == '\\':
		return t.escape()
	case t.inClass:
		return t.classChar(c)
	case c == '[':
		t.openClass()
	case c == '(':
		return t.openGroup()
	case c == ')':
		if len(t.verbose) > 1 {
			t.verbose = t.verbose[:len(t.verbose)-1]
		}
		t.emit(c)
	default:
		t.emit(c)
	}
	return nil
}

func (t *translation) emit(c rune) {
	t.out.WriteRune(c)
	t.pos++
}

// skipVerbose drops whitespace and # comments in x mode, inside classes too.
func (t *translation) skipVerbose(c rune) bool {
	switch {
	case unicode.IsSpace(c):
		t.pos++
	case c == '#':
		for t.pos < len(t.src) && t.src[t.pos] != '\n' {
			t.pos++
		}
	default:
		return false
	}
	return true
}

func (t *translation) openClass() {
	t.inClass = true
	t.emit('[')
	if t.peek(0) == '^' {
		t.emit('^')
	}
	if t.peek(0) == ']' { // a leading ] is a literal in both dialects
		t.out.WriteString(`\]`)
		t.pos++
	}
}

func (t *translation) classChar(c rune) error {
	switch {
	case c == ']':
		t.inClass = false
	case c == '[' && t.peek(1) == ':':
		end := strings.Index(string(t.src[t.pos:]), ":]")
		if end < 0 {
			return fmt.Errorf("unclosed POSIX class")
		}
		n := len([]rune(string(t.src[t.pos:])[:end])) + 2
		t.out.WriteString(string(t.src[t.pos : t.pos+n]))
		t.pos += n
		return nil
	case c == '[':
		return fmt.Errorf("nested character classes are not supported")
	case (c == '&' || c == '~' || c == '-') && t.peek(1) == c && t.peek(2) != ']':
		return fmt.Errorf("character class set operation %q is not supported", string(c)+string(c))
	}
	t.emit(c)
	return nil
}

// openGroup handles "(", "(?:", "(?P<n>" and flag groups. The x flag is
// consumed here because Go has none: the translation itself skips the layout.
func (t *translation) openGroup() error {
	top := t.verbose[len(t.verbose)-1]
	if t.peek(1) != '?' || t.peek(2) == ':' || t.peek(2) == 'P' || t.peek(2) == '<' || t.peek(2) == '=' || t.peek(2) == '!' {
		t.verbose = append(t.verbose, top)
		t.emit('(')
		return nil
	}
	end := t.pos + 2
	for end < len(t.src) && t.src[end] != ')' && t.src[end] != ':' {
		end++
	}
	if end >= len(t.src) {
		return fmt.Errorf("unclosed flag group")
	}
	flags, v := stripVerbose(string(t.src[t.pos+2:end]), top)
	t.pos = end + 1
	if t.src[end] == ':' {
		t.verbose = append(t.verbose, v)
		t.out.WriteString("(?" + flags + ":")
		return nil
	}
	t.verbose[len(t.verbose)-1] = v
	if flags != "" && flags != "-" {
		t.out.WriteString("(?" + flags + ")")
	}
	return nil
}

// stripVerbose removes x from a flag list and returns the x state after it.
func stripVerbose(flags string, on bool) (string, bool) {
	var b strings.Builder
	neg := false
	for _, f := range flags {
		switch {
		case f == '-':
			neg = true
			b.WriteRune(f)
		case f == 'x':
			on = !neg
		default:
			b.WriteRune(f)
		}
	}
	return strings.TrimSuffix(b.String(), "-"), on
}

// escape handles one backslash sequence, inside or outside a class.
func (t *translation) escape() error {
	e := t.peek(1)
	if e < 0 {
		return fmt.Errorf("trailing backslash")
	}
	t.pos += 2
	switch e {
	case 'd', 'D':
		t.out.WriteString(map[rune]string{'d': `\p{Nd}`, 'D': `\P{Nd}`}[e])
	case 'u', 'U':
		return t.unicodeEscape(e)
	case 'p', 'P':
		return t.property(e)
	case 'b', 'B':
		t.boundary = t.boundary || !t.inClass
		t.out.WriteString(`\` + string(e))
	default:
		if in, ok := shorthand(string(e)); ok {
			t.spans(in)
		} else {
			t.out.WriteString(`\` + string(e))
		}
	}
	return nil
}

// spans writes a set of runes, as a class of its own outside of classes.
func (t *translation) spans(in []span) {
	if t.inClass {
		t.out.WriteString(classBody(in))
		return
	}
	t.out.WriteString("[" + classBody(in) + "]")
}

// unicodeEscape rewrites \uXXXX, \u{...} and \UXXXXXXXX to \x{...}.
func (t *translation) unicodeEscape(e rune) error {
	digits := 4
	if e == 'U' {
		digits = 8
	}
	rest := string(t.src[t.pos:])
	var hex string
	switch {
	case strings.HasPrefix(rest, "{"):
		end := strings.IndexByte(rest, '}')
		if end < 0 {
			return fmt.Errorf(`unclosed \%c{`, e)
		}
		hex = rest[1:end]
		t.pos += end + 1
	case len(rest) >= digits:
		hex = rest[:digits]
		t.pos += digits
	default:
		return fmt.Errorf(`incomplete \%c escape`, e)
	}
	t.out.WriteString(`\x{` + hex + `}`)
	return nil
}

// property handles \p{...}. Alphabetic is not a Go category, the rest passes.
func (t *translation) property(e rune) error {
	rest := string(t.src[t.pos:])
	name, width := rest, 0
	if strings.HasPrefix(rest, "{") {
		end := strings.IndexByte(rest, '}')
		if end < 0 {
			return fmt.Errorf(`unclosed \%c{`, e)
		}
		name, width = rest[1:end], end+1
	} else if rest != "" {
		name, width = rest[:1], 1
	}
	if in, ok := shorthand(string(e) + name); ok {
		t.spans(in)
	} else if width == 0 || width == 1 {
		t.out.WriteString(`\` + string(e) + name)
	} else {
		t.out.WriteString(`\` + string(e) + `{` + name + `}`)
	}
	t.pos += width
	return nil
}
