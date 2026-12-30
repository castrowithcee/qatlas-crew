package scenario

import (
	"os/exec"
	"syscall"
)

// shellCommand runs line with cmd.exe, as the SSH service of Windows does. cmd.exe parses its command line itself.
func shellCommand(line string) *exec.Cmd {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + line + `"`}
	return cmd
}
