package overview

import (
	"bytes"
	"regexp"
	"strings"
)

const (
	// binarySniff is how much of a file is searched for a NUL byte, the same window git uses.
	binarySniff = 8000
	// maxLine bounds what is looked at of one line.
	maxLine = 1 << 16
	// generatedLines is how far into a file the mark of generated code is looked for.
	generatedLines = 5
)

var generated = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

type mode uint8

const (
	inCode mode = iota
	inBlock
	inString
)

// scanner classifies the lines of one file; it carries the state that spans lines.
type scanner struct {
	syn     *syntax
	mode    mode
	str     *quote
	docOpen bool // the open string is a docstring, so its lines are comments
	depth   int  // open block comments
	lineNo  int
}

// countCode returns the lines of data that hold code: neither blank nor only comment. A binary and a generated file
// have none. A final line without a line end counts, and CRLF counts as LF.
func countCode(data []byte, syn *syntax) int {
	if bytes.IndexByte(data[:min(len(data), binarySniff)], 0) >= 0 {
		return 0
	}
	s := scanner{syn: syn}
	n := 0
	for len(data) > 0 {
		var line []byte
		line, data, _ = bytes.Cut(data, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		text := string(line[:min(len(line), maxLine)])
		if s.lineNo < generatedLines && generated.MatchString(text) {
			return 0
		}
		if s.line(text) {
			n++
		}
	}
	return n
}

// line reports whether the line holds code. A blank line holds none and keeps the state.
func (s *scanner) line(text string) (code bool) {
	s.lineNo++
	if strings.TrimSpace(text) == "" {
		return false
	}
	if s.lineNo == 1 && s.syn.shebang && strings.HasPrefix(text, "#!") {
		return true
	}
	comment := false
	for i := 0; i < len(text); {
		switch s.mode {
		case inBlock:
			comment = true
			i = s.inBlock(text, i)
		case inString:
			code, comment = code || !s.docOpen, comment || s.docOpen
			i = s.inString(text, i)
		default:
			var c, cm, stop bool
			i, c, cm, stop = s.inCode(text, i, !code && !comment)
			code, comment = code || c, comment || cm
			if stop {
				return code
			}
		}
	}
	s.endLine(text)
	return code
}

// inBlock moves i past one token of an open block comment.
func (s *scanner) inBlock(text string, i int) int {
	syn, rest := s.syn, text[i:]
	switch {
	case strings.HasPrefix(rest, syn.block[1]) && (!syn.blockAtLineStart || i == 0):
		if s.depth--; s.depth == 0 {
			s.mode = inCode
		}
		return i + len(syn.block[1])
	case syn.nested && strings.HasPrefix(rest, syn.block[0]):
		s.depth++
		return i + len(syn.block[0])
	}
	return i + 1
}

// endLine closes a string that cannot go on, unless an escape continues it.
func (s *scanner) endLine(text string) {
	if s.mode != inString || s.str.multiline {
		return
	}
	n := 0
	for i := len(text) - 1; i >= 0 && text[i] == '\\'; i-- {
		n++
	}
	if !s.str.escape || n%2 == 0 {
		s.mode = inCode
	}
}

// inString moves i past the end of the open string, or to the end of the line.
func (s *scanner) inString(text string, i int) int {
	for i < len(text) {
		switch {
		case s.str.escape && text[i] == '\\':
			i += 2
		case s.str.double && strings.HasPrefix(text[i:], s.str.close+s.str.close):
			i += 2 * len(s.str.close)
		case strings.HasPrefix(text[i:], s.str.close):
			s.mode = inCode
			return i + len(s.str.close)
		default:
			i++
		}
	}
	return len(text)
}

// inCode reads one token of code at i. first is true while nothing but blanks stood before it on the line.
func (s *scanner) inCode(text string, i int, first bool) (next int, code, comment, stop bool) {
	syn := s.syn
	rest := text[i:]
	switch {
	case syn.block[0] != "" && strings.HasPrefix(rest, syn.block[0]) && (!syn.blockAtLineStart || i == 0):
		s.mode, s.depth = inBlock, 1
		return i + len(syn.block[0]), false, true, false
	case syn.lineCommentAt(text, i):
		return len(text), false, true, true
	case syn.codeEscape && rest[0] == '\\':
		return i + 2, true, false, false
	}
	for _, l := range syn.literals {
		if strings.HasPrefix(rest, l) {
			return i + len(l), true, false, false
		}
	}
	for k := range syn.quotes {
		if q := &syn.quotes[k]; strings.HasPrefix(rest, q.open) {
			s.mode, s.str = inString, q
			s.docOpen = q.doc && first
			return i + len(q.open), !s.docOpen, s.docOpen, false
		}
	}
	return i + 1, rest[0] != ' ' && rest[0] != '\t', false, false
}

// lineCommentAt reports whether a line comment starts at i.
func (syn *syntax) lineCommentAt(text string, i int) bool {
	if syn.wordStart && i > 0 && !strings.ContainsRune(" \t;&|(", rune(text[i-1])) {
		return false
	}
	for _, c := range syn.lineComments {
		if strings.HasPrefix(text[i:], c) {
			return true
		}
	}
	return false
}
