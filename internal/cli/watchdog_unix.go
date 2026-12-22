//go:build !windows

package cli

import (
	"os"
	"syscall"
)

// terminalSignals would stop the watchdog once a shell has the terminal.
var terminalSignals = []os.Signal{syscall.SIGTTOU}
