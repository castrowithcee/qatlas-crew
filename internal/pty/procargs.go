package pty

import (
	"bytes"
	"encoding/binary"
)

// parseProcArgs reads the argument vector from the macOS kern.procargs2
// layout: argc as int32, the program path, NUL padding, then argc NUL-ended
// arguments. It returns false if the data is malformed or has no arguments.
func parseProcArgs(b []byte) ([]string, bool) {
	args, _, ok := splitProcArgs(b)
	return args, ok
}

// splitProcArgs is parseProcArgs that also returns what follows the arguments,
// which is the environment.
func splitProcArgs(b []byte) (args []string, env []byte, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	argc := int(int32(binary.NativeEndian.Uint32(b)))
	rest := b[4:]
	i := bytes.IndexByte(rest, 0) // end of the program path
	if argc <= 0 || i < 0 {
		return nil, nil, false
	}
	rest = bytes.TrimLeft(rest[i:], "\x00")
	args = make([]string, 0, min(argc, len(rest)))
	for len(args) < argc {
		j := bytes.IndexByte(rest, 0)
		if j < 0 {
			return nil, nil, false
		}
		args = append(args, string(rest[:j]))
		rest = rest[j+1:]
	}
	return args, rest, true
}

// crewVars reads the two variables of Crew from a NUL separated environment.
// Nothing else of it is kept.
func crewVars(env []byte) (session, pane string) {
	for len(env) > 0 {
		var kv []byte
		kv, env, _ = bytes.Cut(env, []byte{0})
		if len(kv) == 0 {
			break // the end; macOS puts other strings behind it
		}
		if v, ok := bytes.CutPrefix(kv, []byte("QCREW_SESSION=")); ok {
			session = string(v)
		} else if v, ok := bytes.CutPrefix(kv, []byte("QCREW_PANE_ID=")); ok {
			pane = string(v)
		}
	}
	return session, pane
}
