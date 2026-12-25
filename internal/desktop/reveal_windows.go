package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func reveal(path string) error {
	line, ok := explorerLine(path)
	if !ok {
		return os.ErrInvalid
	}
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // its status says nothing
	return nil
}
