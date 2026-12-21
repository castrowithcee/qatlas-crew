//go:build darwin

package pty

import (
	"golang.org/x/sys/unix"
)

const procZombie = 5 // SZOMB in kinfo_proc.p_stat

// sessionTargets returns the pids of all live processes of the session led by
// leader, found through the process table. If the table cannot be read it
// falls back to the process groups of the leader and the foreground job.
func sessionTargets(leader, fg int) []int {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return groupTargets(leader, fg)
	}
	var out []int
	for _, p := range procs {
		pid := int(p.Proc.P_pid)
		if p.Proc.P_stat == procZombie {
			continue
		}
		if sid, err := unix.Getsid(pid); err == nil && sid == leader {
			out = append(out, pid)
		}
	}
	return out
}

func (t *unixTerm) Foreground() (Process, error) {
	select {
	case <-t.ended:
		return Process{}, ErrNoForeground
	default:
	}
	pgrp, err := t.foregroundGroup()
	if err != nil || pgrp <= 0 {
		return Process{}, ErrNoForeground
	}
	// The group leader's pid is the group id. A group whose leader is gone
	// is reported as not determinable.
	b, err := unix.SysctlRaw("kern.procargs2", pgrp)
	if err != nil {
		return Process{}, ErrNoForeground
	}
	args, ok := parseProcArgs(b)
	if !ok {
		return Process{}, ErrNoForeground
	}
	return processFromArgs(args), nil
}
