package testutil

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

// began returns when a process started.
func began(pid int) (time.Time, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return time.Time{}, err
	}
	f := bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:]) // the name before may hold spaces
	if len(f) < 20 {
		return time.Time{}, fmt.Errorf("process %d: %q", pid, b)
	}
	ticks, err := strconv.ParseInt(string(f[19]), 10, 64) // 100 per second since the system started
	if err != nil {
		return time.Time{}, err
	}
	now := time.Now()
	var up unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &up); err != nil {
		return time.Time{}, err
	}
	return now.Add(time.Duration(ticks)*10*time.Millisecond - time.Duration(up.Nano())), nil
}
