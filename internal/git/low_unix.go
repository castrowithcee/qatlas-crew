//go:build unix

package git

import (
	"os/exec"
	"syscall"
)

// runLow runs cmd with a low priority.
func runLow(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10) // without it git is merely faster
	return cmd.Wait()
}
