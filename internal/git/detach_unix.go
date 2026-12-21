//go:build unix

package git

import (
	"os/exec"
	"syscall"
)

// detach starts git in a session of its own, so that neither it nor ssh, gpg or a hook can open the terminal of this
// program to ask a question: without a controlling terminal /dev/tty does not open.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
