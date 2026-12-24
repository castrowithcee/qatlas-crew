//go:build unix

package remote

import (
	"os/exec"
	"syscall"
)

// background takes the terminal away from ssh: the ssh of a jump host does not
// get the options that forbid questions, and could otherwise ask there.
func background(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
