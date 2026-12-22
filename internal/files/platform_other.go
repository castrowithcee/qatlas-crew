//go:build !windows

package files

import (
	"io/fs"
	"syscall"
)

// openFlags keeps the opening of a pipe that just replaced a file from waiting for a writer.
const openFlags = syscall.O_NONBLOCK

// hiddenAttr reports the hidden mark of the system, which only Windows has.
func hiddenAttr(fs.FileInfo) bool { return false }
