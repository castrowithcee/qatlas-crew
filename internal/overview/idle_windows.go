package overview

import (
	"runtime"

	"golang.org/x/sys/windows"
)

var setThreadPriority = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadPriority")

// idle lowers the priority of the thread of this goroutine, which ends with it.
func idle() {
	runtime.LockOSThread()
	const belowNormal = ^uintptr(0) // THREAD_PRIORITY_BELOW_NORMAL, -1
	_, _, _ = setThreadPriority.Call(uintptr(windows.CurrentThread()), belowNormal)
}
