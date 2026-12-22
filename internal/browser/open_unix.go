//go:build !windows

package browser

import (
	"os"
	"os/exec"
	"runtime"
)

// Open shows a web address in the user's browser.
func Open(raw string) error {
	if !Valid(raw) || !reachable(runtime.GOOS, os.Getenv) {
		return ErrNoBrowser
	}
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, raw)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
