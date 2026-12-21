package pty

import (
	"encoding/binary"
	"slices"
	"testing"
)

func procArgsBytes(argc int32, path string, pad int, args ...string) []byte {
	b := binary.NativeEndian.AppendUint32(nil, uint32(argc))
	b = append(b, path...)
	for i := 0; i <= pad; i++ {
		b = append(b, 0)
	}
	for _, a := range args {
		b = append(append(b, a...), 0)
	}
	return append(b, "TERM=x\x00"...) // the environment follows the arguments
}

func TestParseProcArgs(t *testing.T) {
	got, ok := parseProcArgs(procArgsBytes(3, "/usr/bin/node", 3, "node", "my script.js", "--x"))
	if !ok || !slices.Equal(got, []string{"node", "my script.js", "--x"}) {
		t.Fatalf("got %q, %v", got, ok)
	}
	for name, b := range map[string][]byte{
		"short":       {1, 0},
		"no argc":     procArgsBytes(0, "/bin/sh", 0),
		"too few":     procArgsBytes(5, "/bin/sh", 0, "sh"),
		"no path end": append(binary.NativeEndian.AppendUint32(nil, 1), "abc"...),
	} {
		if _, ok := parseProcArgs(b); ok {
			t.Errorf("%s: accepted", name)
		}
	}
}
