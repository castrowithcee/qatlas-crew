// Package testutil holds helpers shared by tests.
package testutil

import (
	"testing"
	"time"
)

const pollInterval = 5 * time.Millisecond

// Wait polls cond until it is true or the deadline passes, and reports which.
func Wait(deadline time.Duration, cond func() bool) bool {
	return WaitEvery(pollInterval, deadline, cond)
}

// WaitEvery is Wait with a longer interval, for a cond that costs something or leaves a trace such as a line in a log.
func WaitEvery(interval, deadline time.Duration, cond func() bool) bool {
	end := time.Now().Add(deadline)
	for {
		if cond() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(interval)
	}
}

// WaitFor fails the test unless cond becomes true within deadline. Tests wait
// with this and never with a fixed sleep.
func WaitFor(t testing.TB, deadline time.Duration, what string, cond func() bool) {
	t.Helper()
	if !Wait(deadline, cond) {
		t.Fatalf("timed out after %s waiting for %s", deadline, what)
	}
}
