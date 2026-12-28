//go:build windows

package pty

import (
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")

// memoryCounters is PROCESS_MEMORY_COUNTERS.
type memoryCounters struct {
	cb, pageFaults              uint32
	peakWorkingSet, workingSet  uintptr
	quotaPeakPaged, quotaPaged  uintptr
	quotaPeakNonPaged, nonPaged uintptr
	pagefile, peakPagefile      uintptr
}

// Windows has no signals: the windows of a process are asked to close, then it
// is terminated. A process without a window can only be terminated.
const endStages = 2

var procPostMessage = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")

const wmClose = 0x0010

// closeWindow is made once: the number of callbacks of a program is limited.
var closeWindow = sync.OnceValue(func() uintptr {
	return windows.NewCallback(func(window windows.HWND, asked *closing) uintptr {
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(window, &pid); err == nil && pid == asked.pid {
			if r, _, _ := procPostMessage.Call(uintptr(window), wmClose, 0, 0); r != 0 {
				asked.some = true
			}
		}
		return 1
	})
})

type closing struct {
	pid  uint32
	some bool
}

// openRunning opens the process if it still runs. The pid is not reused while
// the handle is open.
func openRunning(id ProcessID, access uint32) (windows.Handle, bool) {
	h, err := windows.OpenProcess(access|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(id.PID))
	if err != nil {
		return 0, false
	}
	if state, err := windows.WaitForSingleObject(h, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) ||
		processCreated(h) != id.Start {
		closeHandles(h)
		return 0, false
	}
	return h, true
}

func running(id ProcessID) bool {
	h, ok := openRunning(id, 0)
	if ok {
		closeHandles(h)
	}
	return ok
}

// signalLeftover reports whether the process was asked to end.
func signalLeftover(id ProcessID, stage int) bool {
	h, ok := openRunning(id, windows.PROCESS_TERMINATE)
	if !ok {
		return false
	}
	defer closeHandles(h)
	if stage > 0 {
		return windows.TerminateProcess(h, exitKilled) == nil
	}
	asked := &closing{pid: uint32(id.PID)}
	_ = windows.EnumWindows(closeWindow(), unsafe.Pointer(asked))
	return asked.some
}

func findLeftovers(session string, open map[string][]ProcessID) ([]Leftover, error) {
	table, err := processTable()
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	var found []Leftover
	for pane, members := range open {
		var of []Leftover
		for _, id := range members {
			p, args, ok := inspectWindows(id, table)
			if !ok || id.PID == os.Getpid() || crewOwn(args, exe, session) {
				continue
			}
			p.Pane = pane
			p.describe(args)
			of = append(of, p)
		}
		found = append(found, orphans(of, table)...)
	}
	return found, nil
}

// inspectWindows reads a process, if the pid still names it.
func inspectWindows(id ProcessID, table map[uint32]procEntry) (Leftover, []string, bool) {
	pid := uint32(id.PID)
	entry, ok := table[pid]
	if !ok {
		return Leftover{}, nil, false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return Leftover{}, nil, false
	}
	defer closeHandles(h) // the pid is not reused while the handle is open
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil ||
		uint64(created.HighDateTime)<<32|uint64(created.LowDateTime) != id.Start {
		return Leftover{}, nil, false
	}
	p := Leftover{ID: id, Parent: int(entry.parent), Started: time.Unix(0, created.Nanoseconds()),
		CPU: ticksOf(kernel) + ticksOf(user)}
	counters := memoryCounters{cb: uint32(unsafe.Sizeof(memoryCounters{}))}
	if r, _, _ := syscall.SyscallN(procGetProcessMemoryInfo.Addr(), uintptr(h),
		uintptr(unsafe.Pointer(&counters)), uintptr(counters.cb)); r != 0 {
		p.Memory = uint64(counters.workingSet)
	}
	args, _ := commandLineOf(pid)
	return p, args, true
}

// ticksOf reads a duration in units of 100 ns.
func ticksOf(f windows.Filetime) time.Duration {
	return time.Duration(uint64(f.HighDateTime)<<32|uint64(f.LowDateTime)) * 100
}

// orphans keeps the processes whose chain of parents among members ends at a
// process that has ended.
func orphans(members []Leftover, table map[uint32]procEntry) []Leftover {
	byPID := make(map[int]Leftover, len(members))
	for _, p := range members {
		byPID[p.ID.PID] = p
	}
	var out []Leftover
	for _, p := range members {
		top := p
		for range members {
			up, ok := byPID[top.Parent]
			if !ok || up.ID.Start > top.ID.Start {
				break
			}
			top = up
		}
		_, running := table[uint32(top.Parent)]
		if !running || creationTime(uint32(top.Parent)) > top.ID.Start {
			out = append(out, p)
		}
	}
	return out
}
