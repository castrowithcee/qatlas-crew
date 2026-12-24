//go:build unix

package vt

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// No pipe and no device holds the emulator up.
func TestSourcesPipeAndDevice(t *testing.T) {
	dir := t.TempDir()
	temporary(t, dir)
	e := imageEmulator(t)
	pipe := filepath.Join(dir, "pipe-"+tempMarker)
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(pipe, link); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, path := range []string{pipe, link} {
			refused(t, e, rgb+",t=f", path)
			refused(t, e, rgb+",t=t", path)
		}
		refused(t, e, rgb+",t=f", "/dev/zero")
		refused(t, e, rgb+",t=f", "/proc/self/environ")
		// As after a swap between the check and the opening.
		if f, err := openSource(pipe); err == nil {
			_ = f.Close()
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("a pipe blocks")
	}
	if !there(pipe) {
		t.Error("the pipe is gone")
	}
}
