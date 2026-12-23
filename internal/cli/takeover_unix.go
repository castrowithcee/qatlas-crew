//go:build !windows

package cli

import (
	"os"
	"syscall"
)

// takeOver replaces this process with program. It only returns after a failure.
func takeOver(program string, args ...string) error {
	return syscall.Exec(program, append([]string{program}, args...), os.Environ())
}
