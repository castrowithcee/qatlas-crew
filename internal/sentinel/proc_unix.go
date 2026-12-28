//go:build !windows

package sentinel

import (
	"os/exec"
	"syscall"
)

type processTree struct{}

// prepare gives cmd its own process group, which is killed as a whole.
func prepare(cmd *exec.Cmd) processTree {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return processTree{}
}

func (processTree) started(*exec.Cmd) {}

func (processTree) close() {}
