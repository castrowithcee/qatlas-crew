package pty

import (
	"bytes"
	"encoding/binary"
)

// parseProcArgs reads the argument vector from the macOS kern.procargs2
// layout: argc as int32, the program path, NUL padding, then argc NUL-ended
// arguments. It returns false if the data is malformed or has no arguments.
func parseProcArgs(b []byte) ([]string, bool) {
	if len(b) < 4 {
		return nil, false
	}
	argc := int(int32(binary.NativeEndian.Uint32(b)))
	rest := b[4:]
	i := bytes.IndexByte(rest, 0) // end of the program path
	if argc <= 0 || i < 0 {
		return nil, false
	}
	rest = bytes.TrimLeft(rest[i:], "\x00")
	args := make([]string, 0, argc)
	for len(args) < argc {
		j := bytes.IndexByte(rest, 0)
		if j < 0 {
			return nil, false
		}
		args = append(args, string(rest[:j]))
		rest = rest[j+1:]
	}
	return args, true
}
