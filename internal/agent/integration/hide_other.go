//go:build !windows

package integration

import "os/exec"

// hide does nothing: only Windows opens a window for a program.
func hide(*exec.Cmd) {}
