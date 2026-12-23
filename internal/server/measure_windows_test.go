package server

import (
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	oldProcessCycleTime     = kernel32.NewProc("QueryProcessCycleTime")
	queryThreadCycleTime      = kernel32.NewProc("QueryThreadCycleTime")
	queryPerformanceCounter   = kernel32.NewProc("QueryPerformanceCounter")
	queryPerformanceFrequency = kernel32.NewProc("QueryPerformanceFrequency")
)

// cpuTime returns the processor time this process has used, without the
// programs it has started. It counts cycles: GetProcessTimes charges a whole
// clock tick of 15.6 ms to whoever runs when the clock ticks, which says little
// about a process that only ever runs for a moment.
func oldCPUTime(t *testing.T) time.Duration {
	t.Helper()
	rate := oldCyclesPerSecond(t) // costs time itself, so it comes first
	used := cycles(t, oldProcessCycleTime, windows.CurrentProcess())
	return time.Duration(float64(used) / rate * float64(time.Second))
}

func cycles(t *testing.T, query *windows.LazyProc, of windows.Handle) uint64 {
	t.Helper()
	var n uint64
	if ok, _, err := query.Call(uintptr(of), uintptr(unsafe.Pointer(&n))); ok == 0 {
		t.Fatalf("%s: %v", query.Name, err)
	}
	return n
}

var cycleRate struct {
	once sync.Once
	rate float64
}

// cyclesPerSecond returns how many cycles a thread that never waits uses. An
// interruption only lowers what a try shows, so the best one counts. Each try is
// far shorter than a time slice: next to busy processes a longer one is always
// interrupted.
func oldCyclesPerSecond(t *testing.T) float64 {
	t.Helper()
	cycleRate.once.Do(func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		self := windows.CurrentThread()
		for range 250 {
			start := preciseClock(t)
			used := cycles(t, queryThreadCycleTime, self)
			for preciseClock(t)-start < 2*time.Millisecond {
			}
			used = cycles(t, queryThreadCycleTime, self) - used
			took := preciseClock(t) - start // around the cycles, so that no try shows too many
			cycleRate.rate = max(cycleRate.rate, float64(used)/took.Seconds())
		}
		t.Logf("a processor runs %.0f million cycles per second", cycleRate.rate/1e6)
	})
	return cycleRate.rate
}

// preciseClock is finer than time.Now, which moves in coarse steps on Windows.
func preciseClock(t *testing.T) time.Duration {
	t.Helper()
	read := func(proc *windows.LazyProc) float64 {
		var n int64
		if ok, _, err := proc.Call(uintptr(unsafe.Pointer(&n))); ok == 0 {
			t.Fatalf("%s: %v", proc.Name, err)
		}
		return float64(n)
	}
	return time.Duration(read(queryPerformanceCounter) / read(queryPerformanceFrequency) * float64(time.Second))
}

func processTimes(t *testing.T) time.Duration {
	var c, e, k, u windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &c, &e, &k, &u); err != nil {
		t.Fatal(err)
	}
	n := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration(100 * (n(k) + n(u)))
}

// TestRates compares the unit of the cycles with the nominal rate.
func TestRates(t *testing.T) {
	t.Logf("nominal %.0f, measured %.0f million cycles per second", cyclesPerSecond(t)/1e6, oldCyclesPerSecond(t)/1e6)
}

// processCount returns how many processes and threads the system runs, and what counting processes costs.
func processCount(t *testing.T) (n, threads int, took time.Duration) {
	start := cpuTime(t)
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		n++
		threads += int(e.Threads)
	}
	return n, threads, cpuTime(t) - start
}
