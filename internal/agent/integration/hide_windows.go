package integration

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// hide keeps cmd from opening a window. Windows opens one for each console program of a process that has no console,
// such as the server.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW, HideWindow: true}
}
