package cli

import (
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// RunBridge runs "qcrew remote-bridge NAME", which another machine runs through
// ssh, and returns the exit code.
func RunBridge(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "qcrew: "+remote.BridgeCommand+" is run by qcrew on another machine")
		return 2
	}
	layout, err := store.Home()
	if err == nil {
		err = remote.Bridge(layout, args[0], stdin, stdout)
	}
	if err != nil {
		return fail(stderr, err)
	}
	return 0
}
