//go:build windows

package pty

import (
	"os"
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
