//go:build unix && !linux

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// flushInput drops what waits to be read from the terminal f. It is best effort.
func flushInput(f *os.File) {
	const read = 1 // FREAD: the input queue
	_ = unix.IoctlSetPointerInt(int(f.Fd()), unix.TIOCFLUSH, read)
}
