package ui

import (
	"bytes"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Over a slow connection an answer of the terminal arrives in parts. The reader
// of Bubble Tea takes a part that stalls for an unknown sequence and the rest
// for typed keys, so only whole sequences get to it.

const (
	// escWait is how long an Escape or Alt key may turn out to be the start of
	// an answer, while one is awaited.
	escWait = time.Second
	// answerWait is how long the rest of a recognisable answer may take.
	answerWait = 5 * time.Second
	// maxHeld is more than any answer asked for has. What is longer passes.
	maxHeld = 1024
)

// answerHold holds back the start of an answer until it is whole.
type answerHold struct {
	asked *queries // nil if nothing is ever asked
	now   func() time.Time
	held  []byte
	since time.Time // when the held sequence began
	paste bool      // in a bracketed paste, where nothing is an answer
}

func newAnswerHold(asked *queries) *answerHold { return &answerHold{asked: asked, now: time.Now} }

// feed takes in what was read and returns what can go on.
func (h *answerHold) feed(b []byte) []byte {
	var out []byte
	if len(h.held) > 0 && !h.now().Before(h.deadline()) {
		out = h.expire()
	}
	if len(b) == 0 {
		return out
	}
	// An Escape that came alone is the key if no sequence goes on with it. The
	// plain byte would make Alt of it and what follows.
	if !h.paste && string(h.held) == "\x1b" && bytes.IndexByte([]byte("[]P_"), b[0]) < 0 {
		out, h.held = append(out, kittyEscape...), nil
	}
	before := len(h.held)
	data := append(h.held, b...)
	h.held = nil
	out, at := h.split(out, data)
	if at < len(data) {
		h.held = bytes.Clone(data[at:])
		if at > 0 || before == 0 {
			h.since = h.now()
		}
	}
	return out
}

// split appends the whole sequences of data to out, and returns where the one
// to hold begins.
func (h *answerHold) split(out, data []byte) ([]byte, int) {
	from, at := 0, 0
	for at < len(data) {
		switch {
		case h.paste:
			i := bytes.Index(data[at:], []byte(pasteEnd))
			if i < 0 {
				at = len(data) - partial(data[at:], pasteEnd)
				return append(out, data[from:at]...), at
			}
			at, h.paste = at+i+len(pasteEnd), false
		case data[at] != ansi.ESC:
			at++
		default:
			n, state := sequence(data[at:])
			if state == open && len(data)-at <= maxHeld && h.keeps(len(data)-at) {
				return append(out, data[from:at]...), at
			}
			if state == broken { // the rest of it is not coming
				out = append(out, data[from:at]...)
				from = at + n
			} else {
				h.note(data[at : at+n])
			}
			at += n
		}
	}
	return append(out, data[from:]...), at
}

// keeps reports whether an unfinished sequence of n bytes is held. Up to two
// are also the Escape key or a key with Alt.
func (h *answerHold) keeps(n int) bool { return n > 2 || h.asked.open(h.now()) }

func (h *answerHold) note(seq []byte) {
	switch {
	case string(seq) == pasteStart:
		h.paste = true
	case h.asked != nil:
		h.asked.answered(seq, h.now())
	}
}

// keyLike reports held bytes that go on after the wait, not to be dropped.
func (h *answerHold) keyLike() bool { return len(h.held) > 0 && (h.paste || len(h.held) <= 2) }

func (h *answerHold) deadline() time.Time {
	if h.keyLike() {
		return h.since.Add(escWait)
	}
	return h.since.Add(answerWait)
}

// expire gives up on the held bytes and returns those that were typed. The rest
// of an answer is dropped.
func (h *answerHold) expire() []byte {
	var out []byte
	switch {
	case !h.keyLike():
	case string(h.held) == "\x1b" && !h.paste:
		out = []byte(kittyEscape)
	default:
		out = h.held
	}
	h.held = nil
	return out
}

// partial is the length of the longest end of b that begins marker.
func partial(b []byte, marker string) int {
	for n := min(len(b), len(marker)-1); n > 0; n-- {
		if string(b[len(b)-n:]) == marker[:n] {
			return n
		}
	}
	return 0
}

type sequenceState int

const (
	whole  sequenceState = iota
	open                 // more may follow
	broken               // unfinished for good
)

// sequence says how far the sequence reaches that b, which starts with Escape,
// begins with. Of one that is no control sequence only the Escape counts.
func sequence(b []byte) (int, sequenceState) {
	if len(b) == 1 {
		return 1, open
	}
	switch b[1] {
	case '[':
		i := 2
		for i < len(b) && b[i] >= 0x30 && b[i] <= 0x3f {
			i++
		}
		for i < len(b) && b[i] >= 0x20 && b[i] <= 0x2f {
			i++
		}
		switch {
		case i == len(b):
			return i, open
		case b[i] >= 0x40 && b[i] <= 0x7e:
			return i + 1, whole
		}
		return i, whole
	case ']', 'P', '_', '^', 'X':
		return stringSequence(b)
	}
	return 1, whole
}

// stringSequence is sequence for one that a terminator ends.
func stringSequence(b []byte) (int, sequenceState) {
	for i := 2; i < len(b); i++ {
		switch c := b[i]; {
		case c == ansi.BEL && b[1] == ']', c == ansi.ST, c == ansi.CAN, c == ansi.SUB:
			return i + 1, whole
		case c == ansi.ESC:
			if i+1 == len(b) {
				return len(b), open
			}
			if b[i+1] == '\\' {
				return i + 2, whole
			}
			return i, whole
		case c < ' ' && i > 2:
			return i, broken // no answer has a control character, a key is one
		}
	}
	return len(b), open
}
