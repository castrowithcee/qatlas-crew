//go:build linux || darwin

package pty

import (
	"os"
	"syscall"
)

var endSignals = [...]syscall.Signal{syscall.SIGHUP, syscall.SIGTERM, syscall.SIGKILL}

const endStages = len(endSignals)

// running reports whether the pid still names the process.
func running(id ProcessID) bool {
	st, ok := readStat(id.PID)
	return ok && st.start == id.Start && st.state != 'Z'
}

// signalLeftover reports whether the process was asked to end.
func signalLeftover(id ProcessID, stage int) bool {
	// Pids below 2 would reach a whole group or the system.
	return id.PID > 1 && running(id) && syscall.Kill(id.PID, endSignals[stage]) == nil
}

// findLeftovers reads the processes of the user. A process is detached from an
// open terminal if its session is not that of a program the terminal started.
func findLeftovers(session string, open map[string][]ProcessID) ([]Leftover, error) {
	pids, err := ownPIDs()
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	clock, err := newClock()
	if err != nil {
		return nil, err
	}
	self := os.Getpid()
	roots := map[int]bool{} // sessions of the programs of terminals
	var found []Leftover
	var sessions []int // of found
	holders := map[int]bool{}
	for _, pid := range pids {
		st, ok := readStat(pid)
		if !ok || st.state == 'Z' || pid == self {
			continue
		}
		if st.session == pid && startsTerminals(holders, st.parent, self, session) {
			roots[pid] = true
		}
		if p, ok := inspect(pid, st, session, exe, clock); ok {
			found, sessions = append(found, p), append(sessions, st.session)
		}
	}
	out := found[:0]
	for i, p := range found {
		_, isOpen := open[p.Pane]
		if p.Closed = !isOpen; p.Closed || !roots[sessions[i]] {
			out = append(out, p)
		}
	}
	return out, nil
}

// startsTerminals reports whether pid is this process or the holder of the
// session. known keeps the answers.
func startsTerminals(known map[int]bool, pid, self int, session string) bool {
	if pid == self {
		return true
	}
	is, ok := known[pid]
	if !ok {
		args, _ := processArgs(pid)
		is = len(args) > 1 && args[1] == "holder" && crewRole(args) == session
		known[pid] = is
	}
	return is
}

// inspect describes a process of the session, unless it is one of Crew or its
// pid got another process while it was read.
func inspect(pid int, st procStat, session, exe string, clock clock) (Leftover, bool) {
	of, pane := crewEnv(pid)
	if of != session || pane == "" {
		return Leftover{}, false
	}
	args, _ := processArgs(pid)
	if crewOwn(args, exe, session) {
		return Leftover{}, false
	}
	p := Leftover{ID: ProcessID{PID: pid, Start: st.start}, Parent: st.parent, Pane: pane}
	p.describe(args)
	p.Started, p.CPU, p.Memory = clock.usage(pid, st)
	after, ok := readStat(pid)
	return p, ok && after.start == st.start && after.state != 'Z'
}
