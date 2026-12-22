//go:build linux

package pty

import (
	"os"
	"strconv"
)

// processDir returns the current directory of a process, "" if unknown. The
// name of a deleted directory is marked by the kernel and does not exist.
func processDir(pid int) string {
	dir, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	if err != nil {
		return ""
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	return dir
}
