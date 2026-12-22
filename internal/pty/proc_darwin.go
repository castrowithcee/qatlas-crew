//go:build darwin

package pty

import (
	"slices"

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

// groupMembers returns the pids of a process group, its leader first.
func groupMembers(pgrp int) []int {
	pids := []int{pgrp}
	procs, _ := unix.SysctlKinfoProcSlice("kern.proc.pgrp", pgrp)
	for _, p := range procs {
		if pid := int(p.Proc.P_pid); pid != pgrp && p.Proc.P_stat != procZombie && len(pids) < maxJob {
			pids = append(pids, pid)
		}
	}
	// Children have higher pids than their parents until the numbers wrap.
	slices.Sort(pids[1:])
	return pids
}

func processArgs(pid int) ([]string, bool) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, false
	}
	return parseProcArgs(b)
}
