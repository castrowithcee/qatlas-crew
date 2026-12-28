//go:build windows

package pty

import (
	"slices"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Foreground reports the program that windowsForeground picks among the
// running descendants of the program.
func (t *winTerm) Foreground() (Process, error) {
	job, err := t.foreground(1)
	if err != nil {
		return Process{}, err
	}
	return job[0], nil
}

func (t *winTerm) ForegroundJob() ([]Process, error) { return t.foreground(maxJob) }

func (t *winTerm) Others() ([]Process, error) {
	select {
	case <-t.ended:
		return nil, ErrNoForeground
	default:
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	table, err := recentTable(t.started)
	if err != nil {
		return nil, ErrNoForeground
	}
	t.adoptJob()
	var out []Process
	for _, pid := range t.track(table) {
		if pid == t.pid || len(out) == maxJob {
			continue
		}
		p := Process{ID: ProcessID{PID: int(pid), Start: t.known[pid]}}
		if args, err := commandLineOf(pid); err == nil && len(args) > 0 {
			p.Name, p.Args = windowsName(table[pid].name), args
		}
		out = append(out, p)
	}
	return out, nil
}

// adoptJob records the members of the job, which includes those whose parent
// ended before the tree was looked at. The caller holds t.mu.
func (t *winTerm) adoptJob() {
	pids, _, err := t.jobPIDs()
	if err != nil {
		return
	}
	for _, pid := range pids {
		if _, ok := t.known[pid]; ok {
			continue
		}
		if created := creationTime(pid); created != 0 {
			t.known[pid] = created
		}
	}
}

// foreground returns the foreground program and its running descendants, up to
// limit programs in all.
func (t *winTerm) foreground(limit int) ([]Process, error) {
	select {
	case <-t.ended:
		return nil, ErrNoForeground
	default:
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	table, err := recentTable(t.started)
	if err != nil {
		return nil, ErrNoForeground
	}
	pids := t.frontJob(table, t.track(table), limit)
	leader := pids[0]
	var job []Process
	for _, pid := range pids {
		args, err := commandLineOf(pid)
		if err == nil && len(args) > 0 {
			if pid == t.pid {
				args = plainShell(args)
			}
			job = append(job, Process{Name: windowsName(table[pid].name), Args: args, Own: pid == t.pid,
				ID: ProcessID{PID: int(pid), Start: t.known[pid]}})
		} else if pid == leader {
			return nil, ErrNoForeground
		}
	}
	return job, nil
}

// frontJob returns the pids of the foreground program and of the live programs
// below it, at most limit in all. The caller holds t.mu.
func (t *winTerm) frontJob(table map[uint32]procEntry, live []uint32, limit int) []uint32 {
	var kids []winChild
	parents := map[uint32]uint32{}
	for _, pid := range live {
		parents[pid] = table[pid].parent
		if pid != t.pid && table[pid].parent == t.pid {
			kids = append(kids, winChild{pid: pid, created: t.known[pid]})
		}
	}
	return descendants(windowsForeground(t.pid, windowsName(table[t.pid].name), kids), parents, limit)
}

// Place takes the programs outside the foreground job for those behind it,
// as Windows has no job control.
func (t *winTerm) Place(id ProcessID) (Place, error) {
	select {
	case <-t.ended:
		return "", ErrNoForeground
	default:
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	table, err := recentTable(t.started)
	if err != nil {
		return "", ErrNoForeground
	}
	live, pid := t.track(table), uint32(id.PID)
	switch {
	case pid == t.pid || !slices.Contains(live, pid) || t.known[pid] != id.Start:
		return Gone, nil
	case slices.Contains(t.frontJob(table, live, len(live)+1), pid):
		return Front, nil
	}
	return Behind, nil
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

// tableAge is how old a process table may be when somebody asks about a program.
// Reading it takes milliseconds, and many terminals look at the same time.
const tableAge = 250 * time.Millisecond

// lastTable is the newest process table, which is never changed.
var lastTable struct {
	mu   sync.Mutex
	at   time.Time // when reading it began
	data map[uint32]procEntry
}

// recentTable returns a process table that is at most tableAge old and was read
// after the given time.
func recentTable(after time.Time) (map[uint32]procEntry, error) {
	table, _, err := sharedTable(after, tableAge)
	return table, err
}

// sharedTable returns a process table that is younger than age and was read
// after the given time, and when reading it began. It is never older than one
// returned before.
func sharedTable(after time.Time, age time.Duration) (map[uint32]procEntry, time.Time, error) {
	l := &lastTable
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.data != nil && l.at.After(after) && now.Sub(l.at) < age {
		return l.data, l.at, nil
	}
	data, err := processTable()
	if err == nil {
		l.at, l.data = now, data
	}
	return data, now, err
}

// track records new descendants of the program and returns the running ones.
// The caller holds t.mu. No later call may bring an older table: what that one
// does not know would be forgotten.
func (t *winTerm) track(table map[uint32]procEntry) []uint32 {
	parents := make(map[uint32]uint32, len(table))
	for pid, e := range table {
		parents[pid] = e.parent
	}
	return trackDescendants(t.known, parents, creationTime)
}

// terminateTree ends the running descendants one by one. A pid counts only
// while it names the recorded process. The caller holds t.mu.
func (t *winTerm) terminateTree() {
	table, err := recentTable(time.Now())
	if err != nil {
		return
	}
	for _, pid := range t.track(table) {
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
