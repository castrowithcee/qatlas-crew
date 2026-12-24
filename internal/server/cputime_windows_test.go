package server

import (
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var queryProcessCycleTime = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryProcessCycleTime")

// cpuTime returns the processor time this process has used, without the
// programs it has started. It counts cycles: GetProcessTimes charges a whole
// clock tick of 15.6 ms to whoever runs when the clock ticks, which says little
// about a process that only ever runs for a moment.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var used uint64
	if ok, _, err := queryProcessCycleTime.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&used))); ok == 0 {
		t.Fatalf("%s: %v", queryProcessCycleTime.Name, err)
	}
	return time.Duration(float64(used) / cyclesPerSecond(t) * float64(time.Second))
}

// cyclesPerSecond returns the nominal rate of the processor, at which Windows
// counts cycles whatever the current clock speed is. Measuring the rate instead
// shows too little next to busy processes, which interrupt the measurement.
func cyclesPerSecond(t *testing.T) float64 {
	t.Helper()
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	mhz, _, err := k.GetIntegerValue("~MHz")
	if err != nil {
		t.Fatal(err)
	}
	return float64(mhz) * 1e6
}
