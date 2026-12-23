//go:build windows

package git

import (
	"os/exec"
	"strconv"
	"syscall"
)

// createNoWindow keeps git and what it starts from opening a console window.
const createNoWindow = 0x08000000

// detach hides the console of git. Windows has no call that takes the console from a child for good, so no question is
// asked of it by other means: see actEnv.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
	// A stop ends what git started too: ssh would else run on after git is gone.
	cmd.Cancel = func() error {
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
		if kill.Run() == nil {
			return nil
		}
		return cmd.Process.Kill()
	}
}
