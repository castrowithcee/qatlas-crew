//go:build unix

package remote

import (
	"os/exec"
	"syscall"
)

// background takes the terminal away from ssh: the ssh of a jump host does not
// get the options that forbid questions, and could otherwise ask there.
func background(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// killTree has Cancel also end what ssh has started, such as a proxy command: all of it is in the session of ssh.
func killTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
