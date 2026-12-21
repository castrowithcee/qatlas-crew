package proto

import (
	"bytes"
	"testing"
)

func FuzzReadFrame(f *testing.F) {
	f.Add(header(0, 1))
	f.Add(append(header(2, 1), '{', '}'))
	f.Add(header(MaxFrame, 1))
	f.Add(header(0xFFFFFFFF, 2))
	f.Fuzz(func(t *testing.T, in []byte) {
		ft, p, err := ReadFrame(bytes.NewReader(in))
		if err == nil && (!ft.valid() || len(p) > MaxFrame) {
			t.Fatalf("accepted type %d len %d", ft, len(p))
		}
	})
}

func FuzzDecodeScreen(f *testing.F) {
	for _, s := range []*Screen{exampleFull(), exampleDelta()} {
		b, _ := EncodeScreen(s)
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		s, err := DecodeScreen(in)
		if err != nil {
			return
		}
		// What the reader accepts must encode back to the same bytes.
		out, err := EncodeScreen(s)
		if err != nil || !bytes.Equal(out, in) {
			t.Fatalf("accepted input does not round trip: %v", err)
		}
	})
}

func FuzzDecodeMessage(f *testing.F) {
	for _, m := range exampleMessages() {
		b, _ := EncodeMessage(m)
		f.Add(b)
	}
	f.Add([]byte(`{"kind":"request","id":1,"method":"x","params":[1,2,{"a":null}]}`))
	f.Fuzz(func(t *testing.T, in []byte) {
		if m, err := DecodeMessage(in); err == nil {
			if _, err := EncodeMessage(m); err != nil {
				t.Fatalf("accepted message does not encode: %v", err)
			}
		}
	})
}
