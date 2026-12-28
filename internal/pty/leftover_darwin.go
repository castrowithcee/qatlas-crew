//go:build darwin

package pty

/*
#include <libproc.h>
*/
import "C"

import (
	"fmt"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func ownPIDs() ([]int, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, len(procs))
	for _, p := range procs {
		out = append(out, int(p.Proc.P_pid))
	}
	return out, nil
}

// crewEnv is empty for programs whose environment the system hides.
func crewEnv(pid int) (session, pane string) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return "", ""
	}
	_, env, ok := splitProcArgs(b)
	if !ok {
		return "", ""
	}
	return crewVars(env)
}

type clock struct{ frequency uint64 }

func newClock() (clock, error) {
	// The processor times are in ticks of this timebase.
	f, err := unix.SysctlUint64("hw.tbfrequency")
	if err != nil || f == 0 {
		return clock{}, fmt.Errorf("pty: no timebase of the system (%d, %v)", f, err)
	}
	return clock{frequency: f}, nil
}

func (c clock) usage(pid int, st procStat) (started time.Time, cpu time.Duration, memory uint64) {
	started = time.UnixMicro(int64(st.start))
	var info C.struct_proc_taskinfo
	size := C.int(unsafe.Sizeof(info))
	if C.proc_pidinfo(C.int(pid), C.PROC_PIDTASKINFO, 0, unsafe.Pointer(&info), size) != size {
		return started, 0, 0
	}
	ticks, second := uint64(info.pti_total_user)+uint64(info.pti_total_system), uint64(time.Second)
	nanos := ticks/c.frequency*second + ticks%c.frequency*second/c.frequency
	return started, time.Duration(nanos), uint64(info.pti_resident_size)
}
