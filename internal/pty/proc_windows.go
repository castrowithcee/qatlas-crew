//go:build windows

package pty

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Foreground reports the program that windowsForeground picks among the
// running descendants of the program.
func (t *winTerm) Foreground() (Process, error) {
	select {
	case <-t.ended:
		return Process{}, ErrNoForeground
	default:
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	live, table, err := t.refreshTree()
	if err != nil {
		return Process{}, ErrNoForeground
	}
	var kids []winChild
	for _, pid := range live {
		if pid != t.pid && table[pid].parent == t.pid {
			kids = append(kids, winChild{pid: pid, created: t.known[pid]})
		}
	}
	pid := windowsForeground(t.pid, windowsName(table[t.pid].name), kids)
	args, err := commandLineOf(pid)
	if err != nil || len(args) == 0 {
		return Process{}, ErrNoForeground
	}
	return Process{Name: windowsName(table[pid].name), Args: args}, nil
}

type procEntry struct {
	parent uint32
	name   string
}

// processTable maps the pid of every process to its parent and file name.
func processTable() (map[uint32]procEntry, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer closeHandles(snap)
	out := map[uint32]procEntry{}
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		out[e.ProcessID] = procEntry{parent: e.ParentProcessID, name: windows.UTF16ToString(e.ExeFile[:])}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return nil, err
	}
	return out, nil
}

func creationTime(pid uint32) uint64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer closeHandles(h)
	return processCreated(h)
}

// processCreated returns the creation time of a process, 0 if unknown.
func processCreated(h windows.Handle) uint64 {
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0
	}
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime)
}

// refreshTree records new descendants of the program and returns the running
// ones with the process table. The caller holds t.mu.
func (t *winTerm) refreshTree() ([]uint32, map[uint32]procEntry, error) {
	table, err := processTable()
	if err != nil {
		return nil, nil, err
	}
	parents := make(map[uint32]uint32, len(table))
	for pid, e := range table {
		parents[pid] = e.parent
	}
	return trackDescendants(t.known, parents, creationTime), table, nil
}

// terminateTree ends the running descendants one by one. A pid counts only
// while it names the recorded process. The caller holds t.mu.
func (t *winTerm) terminateTree() {
	live, _, err := t.refreshTree()
	if err != nil {
		return
	}
	for _, pid := range live {
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			continue
		}
		if processCreated(h) == t.known[pid] {
			_ = windows.TerminateProcess(h, exitKilled)
		}
		closeHandles(h)
	}
}

// commandLineOf reads the command line of a process and splits it the way
// CommandLineToArgvW does.
func commandLineOf(pid uint32) ([]string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	defer closeHandles(h)
	// The result is a UNICODE_STRING followed by the text it points to. A
	// size that is not constant keeps buf on the heap, where it cannot move
	// under that pointer.
	var buf []byte
	for n := uint32(512); ; {
		buf = make([]byte, n)
		err = windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation,
			unsafe.Pointer(&buf[0]), uint32(len(buf)), &n)
		if err == nil {
			break
		}
		if int(n) <= len(buf) {
			return nil, err
		}
	}
	s := (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0]))
	if s.Buffer == nil {
		return nil, ErrNoForeground
	}
	return windows.DecomposeCommandLine(windows.UTF16ToString(unsafe.Slice(s.Buffer, s.Length/2)))
}
