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
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	queryProcessCycleTime = kernel32.NewProc("QueryProcessCycleTime")
	queryThreadCycleTime  = kernel32.NewProc("QueryThreadCycleTime")
)

// cpuTime returns the processor time this process has used, without the
// programs it has started. It counts cycles: GetProcessTimes charges a whole
// clock tick of 15.6 ms to whoever runs when the clock ticks, which says little
// about a process that only ever runs for a moment.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	used := cycles(t, queryProcessCycleTime, windows.CurrentProcess())
	return time.Duration(float64(used) / cyclesPerSecond(t) * float64(time.Second))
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
// interruption only lowers what a try shows, so the best one counts.
func cyclesPerSecond(t *testing.T) float64 {
	t.Helper()
	cycleRate.once.Do(func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		self := windows.CurrentThread()
		for range 10 {
			start := clockStep()
			used := cycles(t, queryThreadCycleTime, self)
			end := clockStep()
			for end.Sub(start) < 30*time.Millisecond {
				end = clockStep()
			}
			used = cycles(t, queryThreadCycleTime, self) - used
			cycleRate.rate = max(cycleRate.rate, float64(used)/end.Sub(start).Seconds())
		}
		t.Logf("a processor runs %.0f million cycles per second", cycleRate.rate/1e6)
	})
	return cycleRate.rate
}

// clockStep returns the time when the clock, which moves in coarse steps on
// Windows, has just moved.
func clockStep() time.Time {
	start := time.Now()
	for {
		if now := time.Now(); now.After(start) {
			return now
		}
	}
}

func tickTime(t *testing.T) time.Duration {
	var c, e, k, u windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &c, &e, &k, &u); err != nil {
		t.Fatal(err)
	}
	ticks := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration(100 * (ticks(k) + ticks(u)))
}
