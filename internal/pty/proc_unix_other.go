//go:build unix && !linux && !darwin

package pty

// sessionTargets lists the live process groups of the leader and of the
// foreground job.
// shortcut: a job that moved to a third process group is not found here;
// upgrade by listing the session through the process table of the platform.
func sessionTargets(leader, fg int) []int { return groupTargets(leader, fg) }

// The foreground program is not determinable on this platform yet.
func groupMembers(int) []int { return nil }

func processArgs(int) ([]string, bool) { return nil, false }

func readStat(int) (procStat, bool) { return procStat{}, false }

func processDir(int) string { return "" }
