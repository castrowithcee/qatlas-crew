package pty

import "slices"

// The process tree of a program on Windows, kept without build tags so that
// every platform tests it. The job object does not hold every descendant
// reliably, so Kill and Foreground also follow parent ids.

// trackDescendants adds to known (pid → creation time) every process of
// parents (pid → parent pid) that descends from a known one, and returns the
// known pids that are still running. created returns a creation time, 0 if
// unknown.
//
// Pids are reused, so a child counts only if it started after its parent,
// and, if the parent's pid now names another process, before that one. A
// known pid that has exited is kept while a running process names it as
// parent: grandchildren stay found after their parent ended. Once none
// does, it is dropped, because an exited process starts nothing.
func trackDescendants(known map[uint32]uint64, parents map[uint32]uint32, created func(uint32) uint64) []uint32 {
	memo := map[uint32]uint64{}
	ct := func(pid uint32) uint64 {
		c, ok := memo[pid]
		if !ok {
			c = created(pid)
			memo[pid] = c
		}
		return c
	}
	for grown := true; grown; {
		grown = false
		for pid, parent := range parents {
			if _, ok := known[pid]; ok || !descends(known, parents, ct, pid, parent) {
				continue
			}
			known[pid] = ct(pid)
			grown = true
		}
	}
	var live []uint32
	named := map[uint32]bool{}
	for _, parent := range parents {
		named[parent] = true
	}
	for pid, c := range known {
		_, running := parents[pid]
		switch {
		case running && ct(pid) == c:
			live = append(live, pid)
		case !named[pid]:
			delete(known, pid)
		}
	}
	return live
}

// forgetNewer drops the processes created after their table was read, except
// root. The table meant an earlier owner of the pid, and the new one may be no
// descendant at all. The next table finds a real one.
func forgetNewer(known map[uint32]uint64, root uint32, read uint64) {
	for pid, created := range known {
		if pid != root && created > read {
			delete(known, pid)
		}
	}
}

// descends reports whether pid is a valid child of the known process parent.
func descends(known map[uint32]uint64, parents map[uint32]uint32, ct func(uint32) uint64, pid, parent uint32) bool {
	pc, ok := known[parent]
	if !ok || pid == parent {
		return false
	}
	c := ct(pid)
	if c == 0 || c < pc {
		return false
	}
	if _, running := parents[parent]; running {
		if now := ct(parent); now != pc && c >= now {
			return false // a child of whoever reuses the parent's pid
		}
	}
	return true
}

// descendants lists root and the processes of parents (pid → parent pid) below
// it, parents first and at most limit of them.
func descendants(root uint32, parents map[uint32]uint32, limit int) []uint32 {
	out := []uint32{root}
	for i := 0; i < len(out); i++ {
		var kids []uint32
		for pid, parent := range parents {
			if parent == out[i] && !slices.Contains(out, pid) {
				kids = append(kids, pid)
			}
		}
		slices.Sort(kids)
		out = append(out, kids...)
	}
	return out[:min(len(out), limit)]
}
