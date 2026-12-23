package proto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// MaxFrame is the largest payload of a frame.
const MaxFrame = 2 << 20

const headerLen = 5

// FrameType tells how to read a frame payload.
type FrameType uint8

// Frame types.
const (
	FrameControl FrameType = 1
	FrameScreen  FrameType = 2
	FramePing    FrameType = 3
	FramePong    FrameType = 4
	FrameImage   FrameType = 5
	// FramePlacements carries the placements of the images of a pane.
	FramePlacements FrameType = 6
)

// Errors for frames the reader or writer refuses.
var (
	ErrFrameTooLarge = errors.New("proto: frame exceeds size limit")
	ErrBadFrame      = errors.New("proto: malformed frame")
)

func (t FrameType) valid() bool { return t >= FrameControl && t <= FramePlacements }

func (t FrameType) empty() bool { return t == FramePing || t == FramePong }

// WriteFrame writes one frame with a single call to w.Write.
func WriteFrame(w io.Writer, t FrameType, payload []byte) error {
	if len(payload) > MaxFrame {
		return ErrFrameTooLarge
	}
	if !t.valid() || (t.empty() && len(payload) != 0) {
		return fmt.Errorf("%w: type %d with %d bytes", ErrBadFrame, t, len(payload))
	}
	buf := make([]byte, headerLen, headerLen+len(payload))
	binary.BigEndian.PutUint32(buf, uint32(len(payload)))
	buf[4] = byte(t)
	_, err := w.Write(append(buf, payload...))
	return err
}

// ReadFrame reads one frame. At a clean end of stream it returns io.EOF.
func ReadFrame(r io.Reader) (FrameType, []byte, error) { return readFrame(r, MaxFrame) }

func readFrame(r io.Reader, limit int) (FrameType, []byte, error) {
	var h [headerLen]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[:4])
	t := FrameType(h[4])
	switch {
	case !t.valid():
		return 0, nil, fmt.Errorf("%w: unknown type %d", ErrBadFrame, t)
	case n > uint32(limit):
		return 0, nil, ErrFrameTooLarge
	case t.empty() && n != 0:
		return 0, nil, fmt.Errorf("%w: type %d with payload", ErrBadFrame, t)
	case n == 0:
		return t, nil, nil
	}
	// The buffer grows with the data that arrives, so a peer that announces
	// a size and then stops reserves nothing beyond what it sent.
	var buf bytes.Buffer
	if _, err := io.CopyN(&buf, r, int64(n)); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return 0, nil, err
	}
	return t, buf.Bytes(), nil
}
