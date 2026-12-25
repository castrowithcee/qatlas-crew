//go:build !windows

package cli

import (
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

// The machine shown last shows again, and stays usable when the session here
// ends.
func TestAttachShowsASavedMachine(t *testing.T) {
	here, there := otherMachine(t)
	startSession(t, there, "work")
	one, err := remote.Add(here, "build", "dev@example.com", "work")
	if err != nil {
		t.Fatal(err)
	}
	if err := here.SelectMachine(one.ID); err != nil {
		t.Fatal(err)
	}
	ctl(t, "", 0, "--machine", "build", "space", "create", "--name", "distant", "--dir", shortDir(t), "--", "/bin/sh")

	term, _ := atTerminal(t, "FAR="+os.Getenv("FAR"), "FAKE_BIN="+os.Getenv("FAKE_BIN"))
	expect := func(text string) {
		t.Helper()
		if err := term.WaitForText(deadline, text); err != nil {
			t.Fatalf("%v\n%q", err, term.Output())
		}
	}
	expect("distant")
	qcrew(t, 0, "stop")
	if _, err := term.Write([]byte("echo far-$((6*7))\r")); err != nil {
		t.Fatal(err)
	}
	expect("far-42")
	if _, err := term.Write([]byte(detachKeys)); err != nil {
		t.Fatal(err)
	}
	expect("has ended before")
	expect("code 0")
}
