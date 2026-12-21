//go:build linux

package pty

import (
	"bytes"
	"os"
	"path/filepath"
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

type procStat struct {
	state         byte
	pgrp, session int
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
	f := strings.Fields(string(b[i+1:])) // state ppid pgrp session ...
	if len(f) < 4 {
		return procStat{}, false
	}
	pgrp, _ := strconv.Atoi(f[2])
	sess, _ := strconv.Atoi(f[3])
	return procStat{state: f[0][0], pgrp: pgrp, session: sess}, true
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
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pgrp), "cmdline"))
	if err != nil || len(b) == 0 {
		return Process{}, ErrNoForeground
	}
	args := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
	return processFromArgs(args), nil
}
