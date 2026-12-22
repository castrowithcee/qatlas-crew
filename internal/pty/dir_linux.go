//go:build linux

package pty

import (
	"os"
	"strconv"
)

// processDir returns the current directory of a process, "" if unknown.
func processDir(pid int) string {
	dir, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	if err != nil {
		return ""
	}
	return dir
}
