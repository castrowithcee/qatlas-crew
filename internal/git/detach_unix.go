//go:build unix

package git

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// hide does nothing: only Windows opens a window for a program.
func hide(*exec.Cmd) {}

// detach starts git in a session of its own, so that neither it nor ssh, gpg or a hook can open the terminal of this
// program to ask a question: without a controlling terminal /dev/tty does not open. Git leads the group of the session,
// so a stop ends the whole group: ssh or a hook would else run on after git is gone.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
}
