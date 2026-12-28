package testutil

import "time"

// AliveSince reports whether the process that had this id at the time seen still runs. One that began later has only
// taken over the id. A process whose start is unknown counts as the same.
func AliveSince(pid int, seen time.Time) bool {
	began, err := began(pid)
	return Alive(pid) && (err != nil || !began.After(seen))
}
