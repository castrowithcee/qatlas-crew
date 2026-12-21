package pty

import (
	"os"
	"os/exec"
	"runtime"
)

// DefaultCommand is the shell to start when Options.Command is empty: $SHELL,
// then /bin/sh; on Windows pwsh.exe, then powershell.exe. Only macOS starts a
// login shell.
func DefaultCommand() []string {
	havePwsh := false
	if runtime.GOOS == "windows" {
		_, err := exec.LookPath("pwsh.exe")
		havePwsh = err == nil
	}
	return defaultCommand(runtime.GOOS, os.Getenv("SHELL"), havePwsh)
}

func defaultCommand(goos, shell string, havePwsh bool) []string {
	switch {
	case goos == "windows" && havePwsh:
		return []string{"pwsh.exe"}
	case goos == "windows":
		return []string{"powershell.exe"}
	case shell == "":
		shell = "/bin/sh"
	}
	if goos == "darwin" {
		return []string{shell, "-l"}
	}
	return []string{shell}
}
