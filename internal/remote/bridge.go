package remote

import (
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// BridgeCommand is the first argument of qcrew when ssh runs it on a target,
// followed by the name of a session.
const BridgeCommand = "remote-bridge"

// Bridge connects in and out with the server of a session on this machine,
// which it starts when none runs. It returns when either side ends; the server
// goes on.
func Bridge(l store.Layout, name string, in io.Reader, out io.Writer) error {
	s, err := session.Open(l, name)
	if err != nil {
		return err
	}
	// Before the server is up: the client then waits for it, not for the marker.
	if _, err := fmt.Fprintf(out, "\n%s\n", readyMarker); err != nil {
		return err
	}
	server, err := s.Stream()
	if err != nil {
		return err
	}
	defer server.Close()
	ended := make(chan error, 2)
	go func() {
		_, err := io.Copy(server, in)
		ended <- err
	}()
	go func() {
		_, err := io.Copy(out, server)
		ended <- err
	}()
	// An error here is the other side hanging up.
	<-ended
	return nil
}
