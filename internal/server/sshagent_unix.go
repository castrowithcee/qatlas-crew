//go:build unix

package server

import (
	"os"
	"syscall"
)

// ownSocket reports whether path leads to a socket that belongs to uid.
func ownSocket(path string, uid int) bool {
	st, err := os.Stat(path)
	if err != nil || st.Mode().Type() != os.ModeSocket {
		return false
	}
	owner, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(owner.Uid) == uid
}
