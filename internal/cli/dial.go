package cli

import (
	"context"
	"slices"

	manager "github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// machineCapabilities are clientCapabilities without the handover: beside other machines the client stays, and only
// connects again.
var machineCapabilities = slices.DeleteFunc(slices.Clone(clientCapabilities), func(c string) bool { return c == proto.CapHandover })

// dialer connects to the session here and to those of saved machines. Neither
// asks for anything.
func dialer(s *session.Session, layout store.Layout) manager.Dial {
	return func(ctx context.Context, to remote.Machine, start bool) (*proto.Conn, error) {
		if to.ID == manager.Own {
			dial := s.Connect
			if start {
				dial = s.Start
			}
			return dialUntil(ctx, func() (*proto.Conn, error) { return dial(clientCapabilities...) })
		}
		dial := sshTo(layout, to.Target, to.SSHConfig).Join
		if start {
			dial = sshTo(layout, to.Target, to.SSHConfig).Connect
		}
		return dial(ctx, to.Session, machineCapabilities...)
	}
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
