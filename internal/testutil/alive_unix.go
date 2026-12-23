//go:build unix

package testutil

import "syscall"

// Alive reports whether there is a process with this id.
func Alive(pid int) bool { return syscall.Kill(pid, 0) != syscall.ESRCH }
