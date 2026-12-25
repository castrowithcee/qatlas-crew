//go:build !windows

package ui

import (
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/sys/unix"
)

// openInput returns the options for reading the terminal and what to call at
// the end.
func openInput(*queries) ([]tea.ProgramOption, func(), error) {
	return nil, func() {}, nil
}

// readable waits for input on fd and reports whether there is some. Select, as
// poll does not work for terminals on macOS.
func readable(fd uintptr, wait time.Duration) bool {
	end := time.Now().Add(wait)
	for {
		var set unix.FdSet
		set.Set(int(fd))
		left := unix.NsecToTimeval(max(time.Until(end), 0).Nanoseconds())
		n, err := unix.Select(int(fd)+1, &set, nil, nil, &left)
		if !errors.Is(err, unix.EINTR) {
			return err == nil && n > 0
		}
	}
}
