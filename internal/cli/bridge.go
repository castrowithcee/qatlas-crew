package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// RunBridge runs "qcrew remote-bridge NAME [status|join]", which another machine
// runs through ssh, and returns the exit code.
func RunBridge(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	mode := ""
	if len(args) == 2 {
		mode = args[1]
	}
	if len(args) != 1 && mode != remote.StateArgument && mode != remote.JoinArgument {
		fmt.Fprintln(stderr, "qcrew: "+remote.BridgeCommand+" is run by qcrew on another machine")
		return 2
	}
	layout, err := store.Home()
	switch {
	case err != nil:
	case mode == remote.StateArgument:
		err = remote.State(layout, args[0], stdout)
	default:
		err = remote.Bridge(layout, args[0], mode != remote.JoinArgument, stdin, stdout)
	}
	if err != nil {
		code := fail(stderr, err)
		if mode == remote.JoinArgument && (errors.Is(err, session.ErrNotRunning) || errors.Is(err, session.ErrUnknown)) {
			code = remote.ExitNotRunning
		}
		return code
	}
	return 0
}
