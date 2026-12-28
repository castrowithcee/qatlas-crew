//go:build unix

package pty

// procStat is what the system tells about a process.
type procStat struct {
	state         byte // 'Z' for a zombie
	pgrp, session int
	parent        int
	start         uint64
	cpu, rss      uint64 // only on Linux: clock ticks and pages
}

func (t *unixTerm) process(pid int, args []string) Process {
	p := processFromArgs(args)
	p.Own = pid == t.pid
	if st, ok := readStat(pid); ok {
		p.ID = ProcessID{PID: pid, Start: st.start}
	}
	return p
}

// Place follows live_pane_process_group of herdr (src/platform), see
// THIRD_PARTY_NOTICES.md. Beyond that, the program of the terminal itself can
// be behind a job it has given the terminal to.
func (t *unixTerm) Place(id ProcessID) (Place, error) {
	select {
	case <-t.ended:
		return "", ErrNoForeground
	default:
	}
	st, ok := readStat(id.PID)
	if !ok || st.state == 'Z' || st.state == 'X' || st.start != id.Start || st.session != t.pid {
		return Gone, nil
	}
	fg, err := t.foregroundGroup()
	switch {
	case err != nil:
		return "", err
	case st.pgrp == t.pid && (id.PID != t.pid || fg == t.pid):
		return Gone, nil
	case st.pgrp == fg:
		return Front, nil
	}
	return Behind, nil
}
