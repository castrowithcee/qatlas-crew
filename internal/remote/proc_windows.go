package remote

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// background gives ssh a hidden console of its own, so that it cannot ask in
// the one of the user.
func background(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

// killTree has nothing to do: what ssh starts ends when its pipes close.
func killTree(*exec.Cmd) {}
