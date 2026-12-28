package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// BridgeCommand is the first argument of qcrew when ssh runs it on a target,
// followed by the name of a session.
const BridgeCommand = "remote-bridge"

// StateArgument after the name asks BridgeCommand only whether the server runs.
const StateArgument = "status"

// JoinArgument after the name keeps BridgeCommand from starting a server. Without one it ends with ExitNotRunning.
const (
	JoinArgument   = "join"
	ExitNotRunning = 3
)

const stateRunning = "running"

// State writes whether the server of a session on this machine runs. It starts
// none, and a server that cannot be talked to is an error.
func State(l store.Layout, name string, out io.Writer) error {
	s, err := session.Open(l, name)
	if err != nil {
		return err
	}
	state := stateRunning
	conn, err := s.Connect()
	switch {
	case errors.Is(err, session.ErrUnknown), errors.Is(err, session.ErrNotRunning):
		state = "stopped"
	case err != nil:
		return err
	default:
		_ = conn.Close()
	}
	_, err = fmt.Fprintln(out, state)
	return err
}

// tellRenewal writes the line about an older server before the marker, where a client that does not know it takes it for
// words of the login shell.
func tellRenewal(out io.Writer, r session.Renewal) error {
	if r == (session.Renewal{}) {
		return nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "\n%s%s\n", renewalLine, b)
	return err
}

// Bridge connects in and out with the server of a session on this machine,
// which it starts, if start is set, when none runs. An older server than this program is then replaced first, if
// nothing ends with it. It returns when either side ends; the server goes on.
func Bridge(l store.Layout, name string, start bool, in io.Reader, out io.Writer) error {
	s, err := session.Open(l, name)
	if err != nil {
		return err
	}
	if start {
		if err := tellRenewal(out, s.Refresh()); err != nil {
			return err
		}
	} else {
		conn, err := s.Connect()
		if err != nil {
			return err
		}
		_ = conn.Close()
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
