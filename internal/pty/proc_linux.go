//go:build linux

package pty

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// sessionTargets returns the pids of all live processes of the session led by
// leader. It also finds jobs a shell moved to their own process group.
func sessionTargets(leader, _ int) []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return groupTargets(leader, 0)
	}
	var out []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if st, ok := readStat(pid); ok && st.session == leader && st.state != 'Z' {
			out = append(out, pid)
		}
	}
	return out
}

// readStat parses /proc/<pid>/stat. The command name in parentheses may hold
// spaces, so fields are counted from the last ')'.
func readStat(pid int) (procStat, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return procStat{}, false
	}
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return procStat{}, false
	}
	f := strings.Fields(string(b[i+1:])) // state ppid pgrp session ... starttime
	if len(f) < 20 {
		return procStat{}, false
	}
	parent, _ := strconv.Atoi(f[1])
	pgrp, _ := strconv.Atoi(f[2])
	sess, _ := strconv.Atoi(f[3])
	start, _ := strconv.ParseUint(f[19], 10, 64) // in clock ticks since the start of the system
	st := procStat{state: f[0][0], parent: parent, pgrp: pgrp, session: sess, start: start}
	if len(f) > 21 {
		user, _ := strconv.ParseUint(f[11], 10, 64)
		system, _ := strconv.ParseUint(f[12], 10, 64)
		st.cpu = user + system
		st.rss, _ = strconv.ParseUint(f[21], 10, 64)
	}
	return st, true
}

// groupMembers returns the pids of a process group: its leader, what descends
// from it, then what was started beside it, as in a pipeline.
func groupMembers(pgrp int) []int {
	pids := []int{pgrp}
	add := func(parent int) {
		for _, pid := range children(parent) {
			if st, ok := readStat(pid); ok && st.pgrp == pgrp && st.state != 'Z' && !slices.Contains(pids, pid) {
				pids = append(pids, pid)
			}
		}
	}
	leader, ok := readStat(pgrp)
	beside := ok && leader.session != pgrp
	for i := 0; i < len(pids) && len(pids) < maxJob; i++ {
		add(pids[i])
		if i == len(pids)-1 && beside {
			beside = false
			add(leader.parent)
		}
	}
	return pids[:min(len(pids), maxJob)]
}

// children lists the direct children of a process. A child belongs to the
// thread that started it.
func children(pid int) []int {
	files, _ := filepath.Glob("/proc/" + strconv.Itoa(pid) + "/task/*/children")
	var out []int
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, s := range strings.Fields(string(b)) {
			if child, err := strconv.Atoi(s); err == nil {
				out = append(out, child)
			}
		}
	}
	return out
}

func processArgs(pid int) ([]string, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00"), true
}
