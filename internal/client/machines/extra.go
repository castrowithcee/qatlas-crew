package machines

import (
	"context"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

// extraTimeout is longer than heartbeatTimeout: on a slow line much is on its way before an answer.
const extraTimeout = 30 * time.Second

// Extra returns how to open another connection to a machine, for work that would hold up the one of its client. It
// belongs to the caller, who closes it. The function may be called from any goroutine and more than once. It asks for
// nothing and starts no server.
func (m *Manager) Extra(id string) (func(ctx context.Context) (*proto.Conn, error), error) {
	l := m.find(id)
	if l == nil {
		return nil, remote.ErrUnknownMachine
	}
	to, dial := l.saved, m.o.DialExtra
	return func(ctx context.Context) (*proto.Conn, error) {
		conn, err := dial(ctx, to, false)
		if err == nil && to.ID != Own {
			conn.Heartbeat(heartbeatInterval, extraTimeout)
		}
		return conn, err
	}, nil
}
