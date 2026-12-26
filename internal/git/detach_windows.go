//go:build windows

package git

import (
	"os/exec"
	"strconv"
	"syscall"
)

// createNoWindow keeps git and what it starts from opening a console window.
const createNoWindow = 0x08000000

// hide keeps git from opening a window of its own. Windows opens one for each console program of a process that has no
// console, such as the server.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
}

// detach makes a stop end what git started too: ssh would else run on after git is gone. Windows has no call that takes
// the console from a child for good, so no question is asked of it by other means: see actEnv.
func detach(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		hide(kill)
		if kill.Run() == nil {
			return nil
		}
		return cmd.Process.Kill()
	}
}
