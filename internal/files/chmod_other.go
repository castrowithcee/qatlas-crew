//go:build !linux && !windows

package files

import "golang.org/x/sys/unix"

// chmodAt sets the mode of the entry name of the open folder dir and never follows a link.
func chmodAt(dir int, name string, mode uint32) error {
	return unix.Fchmodat(dir, name, mode, unix.AT_SYMLINK_NOFOLLOW)
}
