package machines

import (
	"context"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

const (
	heartbeatInterval = 5 * time.Second
	heartbeatTimeout  = 10 * time.Second
	// attachTimeout is how long a server that answers may take for its state.
	attachTimeout = 60 * time.Second

	firstDelay = 500 * time.Millisecond
	maxDelay   = 120 * time.Second
	// maxOwnDelay is shorter: no network is to blame for the server here.
	maxOwnDelay = 30 * time.Second
	// stablePeriod is how long a connection must last to count as a success.
	stablePeriod = 60 * time.Second

	lookInterval = time.Second
	// sleepGap between two looks means that this machine was asleep.
	sleepGap = 5 * time.Second
	// While the network comes back after that, attempts follow each other soon.
	recoveryPeriod = 30 * time.Second
	recoveryDelay  = 2 * time.Second
)

// retryDelay is the pause after so many failures in a row.
func retryDelay(failures int) time.Duration {
	return min(firstDelay<<min(max(failures-1, 0), 8), maxDelay)
}

// recovery is the time when this machine woke up last.
type recovery struct{ since time.Time }

func (r recovery) limit(delay time.Duration) time.Duration {
	if time.Since(r.since) < recoveryPeriod {
		return min(delay, recoveryDelay)
	}
	return delay
}

// start tries to connect, in a goroutine of its own.
func (m *Manager) start(l *link) {
	if m.ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	a := &attempt{cancel: cancel, front: l == m.selected, size: m.o.Size}
	l.attempt, l.next = a, time.Time{}
	saved, dir := l.saved, m.dir(l)
	start := l.asked || !l.own() && !l.ended
	m.work.Go(func() {
		defer cancel()
		c, err := m.connect(ctx, a, saved, start, dir)
		m.post(func() { m.finish(l, a, c, err) })
	})
}

// connect runs beside the goroutine of the Manager, of which it uses only what
// never changes.
func (m *Manager) connect(ctx context.Context, a *attempt, to remote.Machine, start bool, dir string) (*client.Client, error) {
	conn, err := m.o.Dial(ctx, to, start)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, attachTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	var env []api.ClientEnv
	if to.ID == Own {
		env = m.o.Env
	} else { // the end of the server here closes the connection, and while it is busy it is not lost
		conn.Heartbeat(heartbeatInterval, heartbeatTimeout)
	}
	var c *client.Client
	if a.front {
		c, err = client.Attach(conn, a.size, dir, env...)
	} else {
		c, err = client.AttachBackground(conn, a.size, env...)
	}
	if !stop() && err == nil {
		c.Close()
		c, err = nil, ctx.Err()
	}
	if err != nil {
		_ = conn.Close()
	}
	return c, err
}

// woke is called after this machine was asleep. Attempts from before hang in a
// network that is gone. What still seems connected finds out by itself.
func (m *Manager) woke() {
	m.recovery.since = time.Now()
	for _, l := range m.links {
		switch {
		case l.attempt != nil:
			l.attempt.cancel()
			m.start(l)
		case !l.next.IsZero():
			m.start(l)
		}
	}
}

// finish takes over what an attempt came to.
func (m *Manager) finish(l *link, a *attempt, c *client.Client, err error) {
	if l.attempt != a { // nobody waits for it any more
		if c != nil {
			m.work.Go(c.Leave())
		}
		return
	}
	l.attempt = nil
	switch {
	case err == nil:
		l.connected(m, c, a.front, a.size)
		m.place(l)
	case errors.Is(err, client.ErrNoBackground) && l == m.selected:
		m.start(l) // selected meanwhile, and in the foreground it works
	default:
		m.failed(l, err)
	}
}

// lookOut follows the directory of saved machines and notices when this machine
// was asleep.
func (m *Manager) lookOut(w *remote.Watch, trouble error) {
	tick := time.NewTicker(lookInterval)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-tick.C:
		}
		if proto.Slept(last, time.Now(), sleepGap) {
			m.post(m.woke)
		}
		all, changed, err := w.Machines()
		if changed || reason(err) != reason(trouble) {
			m.post(func() {
				if m.trouble = err; changed {
					m.apply(all)
				}
			})
		}
		trouble = err
		last = time.Now() // the directory may have been locked for a while
	}
}
