//go:build windows

package git

import "os/exec"

const belowNormalPriority = 0x00004000

// runLow runs cmd, which hide has prepared, with a low priority.
func runLow(cmd *exec.Cmd) error {
	cmd.SysProcAttr.CreationFlags |= belowNormalPriority
	return cmd.Run()
}
