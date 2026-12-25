//go:build !windows

package desktop

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// revealTimeout ends a program that hangs.
const revealTimeout = 5 * time.Second

func reveal(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), revealTimeout)
	defer cancel()
	if runtime.GOOS == "darwin" {
		return exec.CommandContext(ctx, "open", "-R", path).Run()
	}
	args := showItems(path)
	if exec.CommandContext(ctx, args[0], args[1:]...).Run() == nil {
		return nil
	}
	cmd := exec.Command("xdg-open", filepath.Dir(path)) // it may run as long as the file manager
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
