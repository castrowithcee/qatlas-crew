package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// flushInput drops what waits to be read from the terminal f. It is best effort.
func flushInput(f *os.File) { _ = unix.IoctlSetInt(int(f.Fd()), unix.TCFLSH, unix.TCIFLUSH) }
