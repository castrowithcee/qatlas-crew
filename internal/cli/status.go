// The status command and its parts follow herdr (src/cli/status.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package cli

import (
	"errors"
	"os"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// States of the server of a session.
const (
	serverRunning     = "running"
	serverNotRunning  = "not_running"
	serverInterrupted = "interrupted" // its programs run without it
)

// serverStatus is how the server of a session stands. Compatible and stale are
// nil where nothing can be said.
type serverStatus struct {
	session, state, socket string
	version                string // "" if unknown
	protocol               int    // 0 if unknown
	compatible, stale      *bool
	restart                bool
}

func (c *control) statusCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "status", Short: "Show the version of this program and how the server of the session stands",
		Example: "  qcrew status --output json", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return c.writeStatus(func(s serverStatus) []output.Field {
				return append(prefixed("client_", clientFields()), prefixed("server_", s.fields())...)
			})
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use: "server", Short: "Show how the server of the session stands", Args: cobra.NoArgs,
		Example: "  qcrew status server",
		RunE:    func(*cobra.Command, []string) error { return c.writeStatus(serverStatus.fields) },
	}, &cobra.Command{
		Use: "client", Short: "Show the version of this program", Args: cobra.NoArgs,
		Example: "  qcrew status client",
		RunE: func(*cobra.Command, []string) error {
			if err := c.hereOnly(); err != nil {
				return err
			}
			return c.write(output.Object{Fields: clientFields()})
		},
	})
	return cmd
}

func (c *control) writeStatus(fields func(serverStatus) []output.Field) error {
	if err := c.hereOnly(); err != nil {
		return err
	}
	s, err := c.serverStatus()
	if err != nil {
		return err
	}
	return c.write(output.Object{Fields: fields(s)})
}

func prefixed(prefix string, fields []output.Field) []output.Field {
	for i := range fields {
		fields[i].Name = prefix + fields[i].Name
	}
	return fields
}

func clientFields() []output.Field {
	binary, err := os.Executable()
	if err != nil {
		binary = "unknown"
	}
	return []output.Field{
		{Name: "version", Value: buildinfo.Version},
		{Name: "protocol", Value: int64(proto.Version)},
		{Name: "binary", Value: binary},
	}
}

func (s serverStatus) fields() []output.Field {
	var version, protocol, compatible, stale any
	if s.version != "" {
		version = s.version
	}
	if s.protocol != 0 {
		protocol = int64(s.protocol)
	}
	if s.compatible != nil {
		compatible = *s.compatible
	}
	if s.stale != nil {
		stale = *s.stale
	}
	return []output.Field{
		{Name: "session", Value: s.session},
		{Name: "status", Value: s.state},
		{Name: "version", Value: version},
		{Name: "protocol", Value: protocol},
		{Name: "compatible", Value: compatible},
		{Name: "restart_needed", Value: s.restart},
		{Name: "binary_stale", Value: stale},
		{Name: "socket", Value: s.socket},
		{Name: "hint", Value: s.hint()},
	}
}

// hint says what to do about a server that does not fit, "" if it does.
func (s serverStatus) hint() string {
	restart := "'qcrew session restart " + s.session + "' keeps the programs"
	switch {
	case s.state == serverInterrupted:
		return "the programs run without a server, " + restart
	case s.compatible != nil && !*s.compatible:
		return "the server speaks another protocol version, " + restart
	case s.stale != nil && *s.stale:
		return "the server is of another version than this program, " + restart
	}
	return ""
}

// serverStatus asks the server of the session without starting one.
func (c *control) serverStatus() (serverStatus, error) {
	layout, err := store.Home()
	if err != nil {
		return serverStatus{}, err
	}
	s, err := session.Open(layout, c.sessionName())
	if err != nil {
		return serverStatus{}, err
	}
	out := serverStatus{session: s.Name(), state: serverRunning}
	if out.socket, err = s.Address(); err != nil {
		return out, err
	}
	conn, err := s.Connect()
	switch {
	case errors.Is(err, session.ErrUnknown):
		out.state = serverNotRunning
	case errors.Is(err, session.ErrNotRunning):
		out.state = serverNotRunning
		if s.HoldsPrograms() {
			out.state, out.restart = serverInterrupted, true
		}
	case errors.Is(err, session.ErrOtherVersion):
		out.compatible, out.restart = new(bool), true
	case err != nil:
		return out, err
	default:
		agreed := conn.Agreed()
		_ = conn.Close()
		compatible, stale := true, agreed.Peer != buildinfo.Version
		out.version, out.protocol, out.compatible, out.stale = agreed.Peer, agreed.Version, &compatible, &stale
	}
	return out, nil
}
