package pty

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

const envHelper = "LEFTOVER_HELPER"

// TestLeftoverHelper is not a test but the program that the search tests run in
// a terminal: it starts a copy of itself that detaches, and ends.
func TestLeftoverHelper(t *testing.T) {
	switch os.Getenv(envHelper) {
	case "stay":
		time.Sleep(2 * time.Minute) // ends by itself should the test not get to it
		os.Exit(0)
	case "launch":
		cmd := exec.Command(os.Args[0], "-test.run=^TestLeftoverHelper$")
		cmd.Args[0] = "detached-helper" // the test program itself counts as Crew
		cmd.Env = append(os.Environ(), envHelper+"=stay")
		detach(cmd)
		if err := cmd.Start(); err != nil {
			os.Exit(1)
		}
		fmt.Printf("detached=%d.\n", cmd.Process.Pid)
		os.Exit(0)
	}
}
