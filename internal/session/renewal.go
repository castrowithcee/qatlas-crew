package session

import (
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// refreshTimeout is longer than a server waits for git before it stays. With the start of the next one it still fits
// into the time that clients of any version wait for the bridge.
const refreshTimeout = 15 * time.Second

// Renewal is what became of the older server of a session that was opened. The zero value means that there was none.
type Renewal struct {
	Version string `json:"version,omitempty"` // of the server that runs now
	Kept    string `json:"kept,omitempty"`    // why that is still an older one
}

// Renewed is the outcome of Renew: peer is the version of the server that runs after it, failed its error.
func Renewed(peer string, failed error) Renewal {
	r := Renewal{Version: peer}
	switch {
	case !Older(peer, buildinfo.Version):
	case failed != nil:
		r.Kept = failed.Error()
	default:
		r.Kept = "another qcrew has replaced it by one of that version"
	}
	return r
}

// Untold is the outcome for an older server without proto.CapHandover, which has to stay: it ignores
// api.Handover.KeepAll. where is "there " for one on another machine.
func (s *Session) Untold(peer, where string) Renewal {
	return Renewed(peer, fmt.Errorf("it cannot tell whether something would end with it. "+
		"Replace it %swith 'qcrew session restart %s'", where, s.name))
}

// Refresh is Renew for whoever opens the session from another machine. It starts no server where none runs. Whatever it
// comes to, the session can be opened afterwards, and any other trouble shows then.
func (s *Session) Refresh() Renewal {
	conn, err := s.connect([]string{proto.CapHandover})
	if err != nil {
		return Renewal{}
	}
	server := conn.Agreed()
	_ = conn.Close()
	if !Older(server.Peer, buildinfo.Version) {
		return Renewal{}
	}
	if !server.Has(proto.CapHandover) {
		return s.Untold(server.Peer, "there ")
	}
	_, failed := s.renew(refreshTimeout, refreshTimeout)
	if conn, err = s.Start(); err != nil {
		return Renewal{}
	}
	defer conn.Close()
	return Renewed(conn.Agreed().Peer, failed)
}
