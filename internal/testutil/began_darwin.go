package testutil

import (
	"time"

	"golang.org/x/sys/unix"
)

// began returns when a process started.
func began(pid int) (time.Time, error) {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(p.Proc.P_starttime.Unix()), nil
}
