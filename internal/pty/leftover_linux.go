//go:build linux

package pty

import (
	"bytes"
	"errors"
	"os"
	"strconv"
	"syscall"
	"time"
)

// userHZ is the unit of the times in /proc, the same for all programs.
const userHZ = 100

func ownPIDs() ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	uid := os.Getuid()
	var out []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) == uid {
			out = append(out, pid)
		}
	}
	return out, nil
}

func crewEnv(pid int) (session, pane string) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	if err != nil {
		return "", ""
	}
	return crewVars(b)
}

type clock struct{ boot time.Time }

func newClock() (clock, error) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return clock{}, err
	}
	for line := range bytes.Lines(b) {
		if v, ok := bytes.CutPrefix(line, []byte("btime ")); ok {
			sec, err := strconv.ParseInt(string(bytes.TrimSpace(v)), 10, 64)
			return clock{boot: time.Unix(sec, 0)}, err
		}
	}
	return clock{}, errors.New("pty: no boot time in /proc/stat")
}

func (c clock) usage(_ int, st procStat) (started time.Time, cpu time.Duration, memory uint64) {
	tick := time.Second / userHZ
	return c.boot.Add(time.Duration(st.start) * tick), time.Duration(st.cpu) * tick, st.rss * uint64(os.Getpagesize())
}
