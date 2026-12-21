package testutil

import (
	"testing"
	"time"
)

func TestWait(t *testing.T) {
	n := 0
	if !Wait(time.Second, func() bool { n++; return n >= 3 }) {
		t.Fatal("condition that becomes true was reported as timeout")
	}
	if Wait(20*time.Millisecond, func() bool { return false }) {
		t.Fatal("never-true condition was reported as success")
	}
}

func TestWaitForSucceeds(t *testing.T) {
	WaitFor(t, time.Second, "true", func() bool { return true })
}
