//go:build windows

package git

import (
	"os/exec"
	"syscall"
)

const belowNormalPriority = 0x00004000

// runLow runs cmd with a low priority.
func runLow(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow | belowNormalPriority, HideWindow: true}
	return cmd.Run()
}
