package cli

import (
	"context"
	"errors"
	"slices"

	manager "github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// machineCapabilities are clientCapabilities without the handover: beside other machines the client stays, and only
// connects again.
var machineCapabilities = slices.DeleteFunc(slices.Clone(clientCapabilities), func(c string) bool { return c == proto.CapHandover })

// dialer connects to the session here and to those of saved machines. Neither
// asks for anything. side hears what became of older servers there. Where a
// server may be started, qcrew there is first brought up to date if the settings say so.
func dialer(s *session.Session, layout store.Layout, side *ui.Sidebar) manager.Dial {
	renewals, updates := side.Renewals, newMachineUpdates(side.Setup.AutoUpdates)
	return func(ctx context.Context, to remote.Machine, start bool) (*proto.Conn, error) {
		if to.ID == manager.Own {
			dial := s.Connect
			if start {
				dial = s.Start
			}
			return dialUntil(ctx, func() (*proto.Conn, error) { return dial(clientCapabilities...) })
		}
		ssh := sshTo(layout, to.Target, to.SSHConfig)
		if !start {
			return ssh.Join(ctx, to.Session, machineCapabilities...)
		}
		updated, note, err := updates.run(ctx, ssh, to)
		if err != nil {
			return nil, err
		}
		if note != "" {
			renewals.Tell(note)
		}
		said := false
		ssh.Renewed = func(r session.Renewal) {
			said = true
			renewals.Add(to.Name, r)
		}
		conn, err := ssh.Connect(ctx, to.Session, machineCapabilities...)
		if err == nil && updated && !said { // no server ran, so none was replaced
			renewals.Add(to.Name, session.Renewal{Version: updates.version})
		}
		return conn, err
	}
}

// extraDialer opens a connection beside that of dialer, for copying files. It starts no server and asks for nothing. An
// ssh of its own keeps keys and screens from waiting for the files. Where that would need a password, it shares the
// connection the user has logged in to.
func extraDialer(s *session.Session, layout store.Layout) manager.Dial {
	return func(ctx context.Context, to remote.Machine, _ bool) (*proto.Conn, error) {
		if to.ID == manager.Own {
			return dialUntil(ctx, func() (*proto.Conn, error) {
				return s.Connect(proto.CapTransfer, proto.CapFileSums, proto.CapFilesReadable)
			})
		}
		return joinApart(ctx, sshTo(layout, to.Target, to.SSHConfig), to.Session)
	}
}

func joinApart(ctx context.Context, ssh remote.SSH, name string) (*proto.Conn, error) {
	ssh.Apart = true
	conn, err := ssh.Join(ctx, name, proto.CapTransfer, proto.CapFileSums, proto.CapFilesReadable)
	if errors.Is(err, remote.ErrAuthRequired) {
		ssh.Apart = false
		conn, err = ssh.Join(ctx, name, proto.CapTransfer, proto.CapFileSums, proto.CapFilesReadable)
	}
	return conn, err
}

// extra is what extraDialer does for the machine of --remote.
func (f *far) extra(ctx context.Context) (*proto.Conn, error) {
	conn, err := joinApart(ctx, f.dialing(), f.session)
	if err == nil {
		manager.WatchExtra(conn)
	}
	return conn, err
}

// dialUntil is dial for as long as ctx. A connection that comes later is closed.
func dialUntil(ctx context.Context, dial func() (*proto.Conn, error)) (*proto.Conn, error) {
	type result struct {
		conn *proto.Conn
		err  error
	}
	done := make(chan result, 1)
	go func() {
		conn, err := dial()
		done <- result{conn, err}
	}()
	select {
	case r := <-done:
		return r.conn, r.err
	case <-ctx.Done():
		go func() {
			if r := <-done; r.err == nil {
				_ = r.conn.Close()
			}
		}()
		return nil, ctx.Err()
	}
}
