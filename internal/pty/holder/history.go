package holder

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// maxResizes bounds the size changes a history holds. Beyond it the oldest is
// left out of the repetition.
const maxResizes = 1024

// history is the recent output of a program: a checkpoint and what came after
// it. The output is limited, the oldest is dropped first.
type history struct {
	limit int

	state     []byte
	statePos  uint64
	stateSize pty.Size

	data    []byte
	start   uint64   // position of data[0]
	resizes []resize // ascending positions from start on, one per position
	size    pty.Size // current size
}

type resize struct {
	pos  uint64
	size pty.Size
}

func newHistory(limit int, size pty.Size) history {
	return history{limit: limit, stateSize: size, size: size}
}

func (h *history) end() uint64 { return h.start + uint64(len(h.data)) }

func (h *history) append(b []byte) {
	h.data = append(h.data, b...)
	// The slack makes moving the data rare.
	if len(h.data) > h.limit+h.limit/4 {
		h.trim(h.end() - uint64(h.limit))
	}
}

func (h *history) resize(s pty.Size) {
	if s == h.size {
		return
	}
	h.size = s
	if n := len(h.resizes); n > 0 && h.resizes[n-1].pos == h.end() {
		h.resizes[n-1].size = s
		return
	}
	h.resizes = append(h.resizes, resize{h.end(), s})
	if len(h.resizes) > maxResizes {
		h.resizes = slices.Delete(h.resizes, 0, 1)
	}
}

// trim drops the output before pos. The last size before it moves to pos.
func (h *history) trim(pos uint64) {
	h.data = h.data[:copy(h.data, h.data[pos-h.start:])]
	h.start = pos
	n := 0
	for n < len(h.resizes) && h.resizes[n].pos <= pos {
		n++
	}
	if n > 0 {
		h.resizes[n-1].pos = pos
		h.resizes = slices.Delete(h.resizes, 0, n-1)
	}
}

// checkpoint replaces everything before pos. The state includes all size
// changes made so far, whatever their position: the caller applied them before
// it took the state. Only if it did not yet, its size is behind the current.
func (h *history) checkpoint(pos uint64, state []byte, size pty.Size) error {
	if pos < h.statePos || pos > h.end() {
		return fmt.Errorf("%w: %d is not within %d and %d", ErrPosition, pos, h.statePos, h.end())
	}
	last := max(pos, h.start)
	if n := len(h.resizes); n > 0 {
		last = max(last, h.resizes[n-1].pos)
	}
	if pos > h.start {
		h.data = bytes.Clone(h.data[pos-h.start:]) // releases the old array
		h.start = pos
	}
	h.resizes = nil
	if size != h.size {
		h.resizes = []resize{{last, h.size}}
	}
	h.state, h.statePos, h.stateSize = state, pos, size
	return nil
}

// forget drops the checkpoint and all output.
func (h *history) forget() {
	*h = history{limit: h.limit, stateSize: h.size, size: h.size, start: h.end()}
}

// replay returns a copy that later output does not change.
func (h *history) replay() *Replay {
	r := &Replay{
		State: h.state, Pos: h.statePos, Size: h.stateSize, End: h.end(),
		Lost: max(h.start, h.statePos) - h.statePos,
	}
	data, at := bytes.Clone(h.data), h.start
	upTo := func(pos uint64) {
		if pos > at {
			r.Steps = append(r.Steps, Step{Data: data[:pos-at]})
			data, at = data[pos-at:], pos
		}
	}
	for _, c := range h.resizes {
		upTo(c.pos)
		r.Steps = append(r.Steps, Step{Size: c.size})
	}
	upTo(h.end())
	return r
}
