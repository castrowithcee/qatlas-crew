package vt

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
)

// A program may name a file or a shared memory object instead of sending the
// pixels. libghostty could load these itself, but it opens a pipe blocking and
// reads up to 400 MB. So its file media stay off: this package finds such a
// command in the stream, reads the source itself and hands libghostty the data
// as a direct transmission. A command it does not read reaches libghostty as
// it is, which answers that the medium is not supported.

const (
	// maxSourceName bounds the base64 of a path or of an object name.
	maxSourceName = 64 << 10
	maxControl    = 256
	// sourceChunk is the data of one command of a rewritten transmission. It
	// encodes to 1 MiB.
	sourceChunk = 3 << 18
	// maxQueryData is what fits into the one command a query may have.
	maxQueryData = 8 << 20
	// endOpenLoad ends a transmission in chunks that the program left open, as
	// a transmission from a source does. It deletes nothing else.
	endOpenLoad = "\x1b_Ga=d,d=i,i=4294967295,q=2\x1b\\"
)

type scanState uint8

const (
	scanGround scanState = iota
	scanEscape
	scanAPC
	scanControl
	scanPayload
)

// sourceScan finds the graphics commands that name a source. It only watches
// the stream, apart from the ESC that may end such a command.
type sourceScan struct {
	state   scanState
	escHeld bool
	control []byte
	payload []byte
}

// next returns the bytes of p to feed now. With end, control and payload hold
// a command whose terminator was left out of before and rest.
func (s *sourceScan) next(p []byte) (before []byte, end bool, rest []byte) {
	if s.escHeld {
		s.escHeld = false
		if p[0] == '\\' {
			s.state = scanGround
			return nil, true, p[1:]
		}
		s.state = scanEscape
		return []byte{0x1b}, false, p
	}
	for i := 0; i < len(p); i++ {
		switch {
		case s.state == scanGround:
			j := bytes.IndexByte(p[i:], 0x1b)
			if j < 0 {
				return p, false, nil
			}
			i, s.state = i+j, scanEscape
		case s.state == scanPayload && p[i] == 0x1b:
			if i+1 == len(p) {
				s.escHeld = true
				return p[:i], false, nil
			}
			if p[i+1] == '\\' {
				s.state = scanGround
				return p[:i], true, p[i+2:]
			}
			s.state = scanEscape
		default:
			s.step(p[i])
		}
	}
	return p, false, nil
}

func (s *sourceScan) step(c byte) {
	switch {
	case c == 0x1b:
		s.state = scanEscape
	case s.state == scanEscape && c == '_':
		s.state = scanAPC
	case s.state == scanAPC && c == 'G':
		s.state, s.control = scanControl, s.control[:0]
	case s.state == scanControl && c == ';' && namesSource(keys(s.control)):
		s.state, s.payload = scanPayload, s.payload[:0]
	case s.state == scanControl && c != ';' && len(s.control) < maxControl:
		s.control = append(s.control, c)
	case s.state == scanPayload && isBase64(c) && len(s.payload) < maxSourceName:
		s.payload = append(s.payload, c)
	default:
		s.state = scanGround
	}
}

func isBase64(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '='
}

// keys returns the keys of a command. As for libghostty the last one counts.
func keys(control []byte) map[string]string {
	out := map[string]string{}
	for _, pair := range strings.Split(string(control), ",") {
		if k, v, ok := strings.Cut(pair, "="); ok {
			out[k] = v
		}
	}
	return out
}

func namesSource(k map[string]string) bool {
	switch k["a"] {
	case "", "t", "T", "q", "f":
		return k["t"] == "f" || k["t"] == "t" || k["t"] == "s"
	}
	return false
}

// HoldSources stops the reading of files and shared memory, for output that
// was printed before: a source is read and removed only once.
func (e *Emulator) HoldSources(hold bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sourcesHeld = hold
}

// AllowTemporary adds a folder, asked for at each use and "" for none, in which
// temporary files are removed too.
func (e *Emulator) AllowTemporary(dir func() string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.temporary = dir
}

// input feeds program output, with the data of the sources it names. The
// caller holds e.mu.
func (e *Emulator) input(p []byte) {
	if e.sources == nil {
		e.feed(p)
		return
	}
	for len(p) > 0 {
		before, end, rest := e.sources.next(p)
		e.feed(before)
		if end {
			e.endSource()
		}
		p = rest
	}
}

func (e *Emulator) endSource() {
	k := keys(e.sources.control)
	var data []byte
	var err error = errSource
	if !e.sourcesHeld {
		var extra []string
		if e.temporary != nil {
			extra = append(extra, e.temporary())
		}
		data, err = readSource(k, e.sources.payload, extra...)
	}
	if err != nil || k["a"] == "q" && len(data) > maxQueryData {
		e.feed([]byte("\x1b\\"))
		return
	}
	// What is no base64 makes libghostty drop the command without an answer.
	e.feed([]byte("!\x1b\\"))
	if k["a"] != "q" {
		e.feed([]byte(endOpenLoad))
	}
	e.feedDirect(k, data)
}

// feedDirect transmits data as the program would have done in the stream.
func (e *Emulator) feedDirect(k map[string]string, data []byte) {
	var control []byte
	for key, v := range k {
		if key != "t" && key != "S" && key != "O" && key != "m" {
			control = fmt.Appendf(control, "%s=%s,", key, v)
		}
	}
	size := sourceChunk
	if k["a"] == "q" {
		size = maxQueryData
	}
	var cmd []byte
	for first := true; first || len(data) > 0; first = false {
		part := data[:min(len(data), size)]
		data = data[len(part):]
		cmd = append(cmd[:0], "\x1b_G"...)
		if first {
			cmd = append(cmd, control...)
		}
		more := byte('0')
		if len(data) > 0 {
			more = '1'
		}
		cmd = append(cmd, 'm', '=', more, ';')
		cmd = base64.StdEncoding.AppendEncode(cmd, part)
		e.feed(append(cmd, 0x1b, '\\'))
	}
}
