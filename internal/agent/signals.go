package agent

import (
	"bytes"
	"strings"
	"unicode"
)

const (
	maxSequence   = 4096 // bytes of a sequence that is still read
	maxSignalText = 256  // characters kept of a title or a progress report
)

// Signals reads the title (OSC 0 and 2) and the progress report (OSC 9) out of
// a program's output, in the exact form the rules expect. It takes the output
// in pieces of any size and keeps at most maxSequence bytes of it.
//
// The parser follows herdr (src/pane/osc.rs, Apache-2.0, see
// THIRD_PARTY_NOTICES.md).
type Signals struct {
	Title, Progress string

	state oscState
	body  []byte
}

type oscState int

const (
	oscGround oscState = iota
	oscEscape          // after ESC
	oscBody            // in an OSC sequence
	oscString          // in another string or a sequence that is too long
	oscEnd             // after ESC in oscBody
)

const (
	bel, can, sub, esc = 0x07, 0x18, 0x1a, 0x1b
)

// Write reads the next piece of output.
func (s *Signals) Write(p []byte) {
	for len(p) > 0 {
		if s.state == oscGround || s.state == oscString {
			// Skip plain output fast.
			i := bytes.IndexAny(p, "\x07\x18\x1a\x1b")
			if i < 0 {
				return
			}
			p = p[i:]
		}
		s.next(p[0])
		p = p[1:]
	}
}

func (s *Signals) next(b byte) {
	if b == can || b == sub {
		s.state = oscGround // both cancel any sequence
		return
	}
	switch s.state {
	case oscGround:
		if b == esc {
			s.state = oscEscape
		}
	case oscEscape:
		s.start(b)
	case oscBody:
		switch {
		case b == bel:
			s.finish()
		case b == esc:
			s.state = oscEnd
		case len(s.body) == maxSequence:
			s.state = oscString
		default:
			s.body = append(s.body, b)
		}
	case oscEnd:
		if b == '\\' {
			s.finish()
		} else {
			s.start(b)
		}
	case oscString:
		if b == esc {
			s.state = oscEscape // ESC \ ends the string, like any other sequence
		} else if b == bel {
			s.state = oscGround
		}
	}
}

// start takes the byte after ESC.
func (s *Signals) start(b byte) {
	switch b {
	case ']':
		s.state, s.body = oscBody, s.body[:0]
	case 'P', 'X', '^', '_':
		s.state = oscString
	case esc:
		s.state = oscEscape
	default:
		s.state = oscGround
	}
}

func (s *Signals) finish() {
	s.state = oscGround
	command, text, ok := bytes.Cut(s.body, []byte(";"))
	if !ok {
		return
	}
	switch string(command) {
	case "0", "2":
		s.Title = signalText(text)
	case "9":
		s.Progress = signalText(text)
	}
}

func signalText(b []byte) string {
	n := 0
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || n == maxSignalText {
			return -1
		}
		n++
		return r
	}, strings.ToValidUTF8(string(b), "\uFFFD"))
}

// Forget drops title and progress, so that the next agent does not inherit
// them. A sequence that has begun is kept.
func (s *Signals) Forget() { s.Title, s.Progress = "", "" }
