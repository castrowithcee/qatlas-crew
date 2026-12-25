package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// openHere connects to the session on this machine. A server that is older than this program is replaced first, in a
// single attempt, and side gets what to say about it. While the old one runs, the session opens with it.
func openHere(s *session.Session, side *ui.Sidebar, stdout io.Writer) (*proto.Conn, error) {
	conn, err := s.Start(clientCapabilities...)
	if err != nil || !session.Older(conn.Agreed().Peer, buildinfo.Version) {
		return conn, err
	}
	_ = conn.Close()
	fmt.Fprintf(stdout, "Updating the server of session %q to %s, its programs go on.\n", s.Name(), buildinfo.Version)
	ended, failed := s.Renew()
	if failed != nil && ended {
		return nil, fmt.Errorf("%w. The old server has ended, the programs of the session go on. Run qcrew again", failed)
	}
	conn, err = s.Start(clientCapabilities...)
	if err != nil {
		return nil, errors.Join(failed, err)
	}
	switch peer := conn.Agreed().Peer; {
	case failed != nil:
		side.NotRenewed = fmt.Sprintf("The server is still of version %s: %v", peer, failed)
	case session.Older(peer, buildinfo.Version):
		side.NotRenewed = fmt.Sprintf("The server is still of version %s, although it was replaced.", peer)
	default:
		side.Renewed = fmt.Sprintf("Updated to %s. All programs keep running.", peer)
	}
	return conn, nil
}

// openAgain opens a session again that gets another server, by the program that is installed now. args are those that
// open it.
func openAgain(s *session.Session, f *far, args []string, stdout io.Writer) error {
	if f == nil {
		fmt.Fprintf(stdout, "Session %q gets another server, opening it again.\n", s.Name())
		if !s.Await() && !s.HoldsPrograms() {
			fmt.Fprintf(stdout, "Session %q has stopped. Its log is %s.\n", s.Name(), s.LogFile())
			return nil
		}
	}
	program, err := release.Installed()
	if err == nil {
		err = takeOver(program, args...)
	}
	var status exitStatus
	if err == nil || errors.As(err, &status) {
		return err
	}
	return fmt.Errorf("the session has another server, but qcrew did not open it again (%w). Run qcrew again", err)
}
