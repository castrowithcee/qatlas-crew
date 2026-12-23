package overview

import (
	"runtime"

	"golang.org/x/sys/unix"
)

// idle lowers the priority of the thread of this goroutine, which ends with it.
func idle() {
	runtime.LockOSThread()
	_ = unix.Setpriority(unix.PRIO_PROCESS, 0, 10) // on Linux 0 is the calling thread
}
