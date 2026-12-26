package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

// flushInput drops what waits to be read from the console f. It is best effort.
func flushInput(f *os.File) { _ = windows.FlushConsoleInputBuffer(windows.Handle(f.Fd())) }
