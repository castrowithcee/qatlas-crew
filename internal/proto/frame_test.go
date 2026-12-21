package proto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	for _, ft := range []FrameType{FrameControl, FrameScreen} {
		for _, payload := range [][]byte{{1}, bytes.Repeat([]byte{7}, 70000), make([]byte, MaxFrame)} {
			gt, got, err := ReadFrame(bytes.NewReader(frameBytes(t, ft, payload)))
			if err != nil || gt != ft || !bytes.Equal(got, payload) {
				t.Fatalf("type %d len %d: got type %d len %d err %v", ft, len(payload), gt, len(got), err)
			}
		}
	}
	for _, ft := range []FrameType{FramePing, FramePong} {
		if gt, p, err := ReadFrame(bytes.NewReader(frameBytes(t, ft, nil))); err != nil || gt != ft || len(p) != 0 {
			t.Fatalf("type %d: %v", ft, err)
		}
	}
}

func TestWriteFrameRefuses(t *testing.T) {
	if err := WriteFrame(io.Discard, FrameControl, make([]byte, MaxFrame+1)); !errors.Is(err, ErrFrameTooLarge) {
		t.Errorf("oversize: %v", err)
	}
	if err := WriteFrame(io.Discard, FramePing, []byte{1}); !errors.Is(err, ErrBadFrame) {
		t.Errorf("ping with payload: %v", err)
	}
	if err := WriteFrame(io.Discard, 9, nil); !errors.Is(err, ErrBadFrame) {
		t.Errorf("unknown type: %v", err)
	}
}

func header(n uint32, t byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, n), t)
}

func TestReadFrameRefuses(t *testing.T) {
	tests := map[string]struct {
		in   []byte
		want error
	}{
		"too large":      {header(MaxFrame+1, 1), ErrFrameTooLarge},
		"huge":           {header(0xFFFFFFFF, 2), ErrFrameTooLarge},
		"unknown type":   {header(0, 9), ErrBadFrame},
		"type zero":      {header(0, 0), ErrBadFrame},
		"ping payload":   {append(header(1, 3), 0), ErrBadFrame},
		"short header":   {[]byte{0, 0}, io.ErrUnexpectedEOF},
		"short payload":  {append(header(100, 1), 1, 2, 3), io.ErrUnexpectedEOF},
		"announced only": {header(MaxFrame, 1), io.ErrUnexpectedEOF},
		"empty":          {nil, io.EOF},
	}
	for name, tc := range tests {
		if _, _, err := ReadFrame(bytes.NewReader(tc.in)); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
}
