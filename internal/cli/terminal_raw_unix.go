//go:build !windows

package cli

import (
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/charmbracelet/x/term"
)

// rawTerminal stops the terminal from editing and echoing input and returns
// what undoes that.
func rawTerminal() (func(), error) {
	before, err := term.MakeRaw(os.Stdin.Fd())
	if err != nil {
		return nil, err
	}
	return func() { _ = term.Restore(os.Stdin.Fd(), before) }, nil
}

func terminalReader() io.Reader { return os.Stdin }

// watchSize gets a value when the size of the terminal may have changed.
func watchSize() (<-chan os.Signal, func()) {
	changed := make(chan os.Signal, 1)
	signal.Notify(changed, syscall.SIGWINCH)
	return changed, func() { signal.Stop(changed) }
}
