//go:build !windows

package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The window of the sessions opens another session in the same process, and stopping that one leaves a choice.
func TestSessionWindowSwitchesAndStops(t *testing.T) {
	l := newHome(t)
	term, _ := atTerminal(t)
	seen := 0
	send := func(keys ...string) {
		t.Helper()
		seen = len(term.Output())
		for _, k := range keys {
			if _, err := term.Write([]byte(k)); err != nil {
				t.Fatal(err)
			}
		}
	}
	// wait looks for what was written since the last keys, as the terminal keeps all that was.
	wait := func(text string) {
		t.Helper()
		if !testutil.Wait(deadline, func() bool { return strings.Contains(term.Output()[seen:], text) }) {
			t.Fatalf("no %q in %q", text, term.Output()[seen:])
		}
	}
	open := func() {
		t.Helper()
		send("\x00", "Session")
		wait("Switch, start")
		send("\r")
	}
	open()
	wait("current")
	send("\x14") // ctrl+t, New
	wait("New session")
	send("two")
	send("\r")
	waitState(t, l, "two", "running")
	wait("\x1b[?1049h") // the user interface of the new session
	stopIn(open, send, wait)
	wait("code 0")
	waitState(t, l, "two", "stopped")
	waitState(t, l, "default", "running")
	qcrew(t, 0, "stop")
}

func stopIn(open func(), send func(...string), wait func(string)) {
	open()
	wait("default")
	send("\x13") // ctrl+s, Stop
	wait("programs of")
	send("\t") // from Cancel to Stop
	send("\r")
	wait("how to go on")
	send("\x1b") // Leave Crew
}
