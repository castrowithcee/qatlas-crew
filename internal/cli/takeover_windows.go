package cli

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// takeOver runs program in this terminal and waits for it, as Windows cannot replace a process. A program that ends
// with another code than 0 is returned as exitStatus.
func takeOver(program string, args ...string) error {
	signal.Ignore(os.Interrupt) // the interrupt is for the program
	cmd := exec.Command(program, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exitStatus(exit.ExitCode())
	}
	return err
}
