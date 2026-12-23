//go:build unix

package ui

import (
	"os"

	"golang.org/x/sys/unix"
)

// windowPixels returns the size of the terminal in pixels, 0 if unknown.
func windowPixels() (w, h int) {
	size, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0
	}
	return int(size.Xpixel), int(size.Ypixel)
}
