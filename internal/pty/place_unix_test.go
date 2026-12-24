//go:build linux || darwin

package pty

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The cases follow the tests of live_pane_process_group in herdr
// (src/platform/mod.rs, Apache-2.0, see THIRD_PARTY_NOTICES.md).
func TestPlace(t *testing.T) {
	// The program below the wrapper is not the leader of its job.
	term, out, _ := startCommand(t, []string{"/bin/sh", "-i"})
	place := func(id ProcessID, want Place) {
		t.Helper()
		var got Place
		var err error
		if !testutil.Wait(wait, func() bool {
			got, err = term.Place(id)
			return got == want && err == nil
		}) {
			t.Fatalf("Place = %q, %v, want %q", got, err, want)
		}
	}
	term.Write([]byte("sh -c 'sleep 303; echo; echo'\n"))
	var id ProcessID
	testutil.WaitFor(t, wait, "sleep below its wrapper", func() bool {
		job, err := term.ForegroundJob()
		if err != nil || len(job) != 2 || job[1].Name != "sleep" {
			return false
		}
		id = job[1].ID
		return true
	})
	place(id, Front)
	place(ProcessID{PID: id.PID, Start: id.Start + 1}, Gone) // the pid is in use again
	other, _, _ := start(t, "read x")
	var foreign Process
	testutil.WaitFor(t, wait, "the program of another terminal", func() bool {
		var err error
		foreign, err = other.Foreground()
		return err == nil
	})
	place(foreign.ID, Gone)

	term.Write([]byte("\x1a")) // ctrl+z
	place(id, Behind)
	shell, err := term.Foreground()
	if err != nil || !shell.Own {
		t.Fatalf("Foreground = %+v, %v", shell, err)
	}
	place(shell.ID, Gone)
	term.Write([]byte("fg\n"))
	place(id, Front)
	term.Write([]byte("\x1a"))
	place(id, Behind)
	term.Write([]byte("kill -9 %1; echo killed=$?\n"))
	waitOutput(t, out, "killed=0")
	place(id, Gone)

	term.Kill()
	if _, err := term.Place(id); !errors.Is(err, ErrNoForeground) {
		t.Fatalf("Place after Kill: %v", err)
	}
}

func TestJobHoldsTheWholePipeline(t *testing.T) {
	term, _, _ := startCommand(t, []string{"/bin/sh", "-i"})
	term.Write([]byte("sleep 306 | sleep 307\n"))
	testutil.WaitFor(t, wait, "both programs", func() bool {
		job, err := term.ForegroundJob()
		return err == nil && len(job) == 2 && job[0].Args[1] == "306" && job[1].Args[1] == "307"
	})
}
