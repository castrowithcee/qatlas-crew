package overview

import (
	"runtime"

	"golang.org/x/sys/unix"
)

// idle puts the thread of this goroutine, which ends with it, into the background.
func idle() {
	runtime.LockOSThread()
	const thread, background = 3, 0x1000 // PRIO_DARWIN_THREAD, PRIO_DARWIN_BG
	_ = unix.Setpriority(thread, 0, background)
}
