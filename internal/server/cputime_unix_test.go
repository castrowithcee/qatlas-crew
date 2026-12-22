//go:build unix

package server

import (
	"syscall"
	"testing"
	"time"
)

// cpuTime returns the processor time this process has used, without the
// programs it has started.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}
