//go:build unix

package vt

import (
	"os"
	"syscall"
)

// openSource does not wait for the other end of a pipe or for a device.
func openSource(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
}
