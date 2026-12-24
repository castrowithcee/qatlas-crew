package machines

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// link is the connection to a machine, or the lack of one.
type link struct {
	saved  remote.Machine
	state  State
	err    error
	client *client.Client // the newest one, see Machine

	// While Connected:
	since time.Time
	front bool     // the client is in the foreground, or on its way there
	size  api.Size // what the machine was told
	deaf  func()   // ends listening to the client

	attempt  *attempt  // under way, or nil
	next     time.Time // when to try again, zero for not at all
	failures int       // attempts without a lasting connection
	ended    bool      // the server ended the last connection in order
	asked    bool      // a person wants the machine, so a server may be started
}

// attempt is one try to connect.
type attempt struct {
	cancel context.CancelFunc
	front  bool
	size   api.Size
}

func (l *link) own() bool { return l.saved.ID == Own }

func (l *link) machine() Machine {
	return Machine{Machine: l.saved, State: l.state, Reason: reason(l.err), Err: l.err, Client: l.client}
}

func (l *link) due() bool { return l.attempt == nil && !l.next.IsZero() && !time.Now().Before(l.next) }

// connected takes over a new client.
func (l *link) connected(m *Manager, c *client.Client, front bool, size api.Size) {
	l.client, l.state, l.err = c, Connected, nil
	l.since, l.front, l.size = time.Now(), front, size
	l.next = time.Time{}
	ctx, stop := context.WithCancel(m.ctx)
	l.deaf = stop
	m.work.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-c.Wake():
				m.poke()
			}
		}
	})
}

// place gives a connected machine the size and puts it into the foreground or
// background, wherever it belongs.
func (m *Manager) place(l *link) {
	if l.state != Connected {
		return
	}
	c, front := l.client, l == m.selected
	if front && l.size != m.o.Size {
		l.size = m.o.Size
		c.SendLatest("size", api.MethodClientResize, l.size)
	}
	if l.front == front {
		return
	}
	l.front = front
	c.SetBackground(!front, func(err error) {
		switch {
		case l.client != c || l.state != Connected:
		case err != nil: // it cannot stay where it would change what others see
			m.lost(l, err)
		case front && l.front:
			c.FirstSpace(m.dir(l))
		}
	})
}

// dir is where the first space of a machine starts. The directory here means
// nothing elsewhere.
func (m *Manager) dir(l *link) string {
	if l.own() {
		return m.o.Dir
	}
	return ""
}

// retry tries a machine that is not connected at once, from the shortest delay.
func (m *Manager) retry(l *link) {
	if l.state == Connected {
		return
	}
	l.state, l.err, l.failures = Connecting, nil, 0
	if l.attempt == nil {
		m.start(l)
	}
}

// lost is called when a connection has ended.
func (m *Manager) lost(l *link, err error) {
	if time.Since(l.since) >= stablePeriod {
		l.failures = 0
	}
	// Whoever stopped the server wants it to stay so.
	l.ended, l.asked = errors.Is(err, io.EOF), false
	m.leave(l)
	m.failed(l, err)
}

// failed notes why there is no connection, and when to try again.
func (m *Manager) failed(l *link, err error) {
	l.state, l.err = stateAfter(err), err
	if l.state != Unreachable {
		l.next = time.Time{}
		return
	}
	l.failures++
	delay := m.recovery.limit(retryDelay(l.failures))
	if l.own() {
		delay = min(delay, maxOwnDelay)
	}
	l.next = time.Now().Add(delay)
	time.AfterFunc(delay, m.poke)
}

// stateAfter tells what only a person can mend from what may pass.
func stateAfter(err error) State {
	is := func(kinds ...error) bool {
		for _, kind := range kinds {
			if errors.Is(err, kind) {
				return true
			}
		}
		return false
	}
	switch {
	case is(remote.ErrAuthRequired, remote.ErrHostKeyUnknown, remote.ErrHostKeyChanged):
		return LoginNeeded
	case is(remote.ErrNotInstalled, remote.ErrOtherVersion, session.ErrOtherVersion, client.ErrNoBackground):
		return Outdated
	}
	return Unreachable
}

// reason is what an error says to the user. Part of it may come from the other
// machine.
func reason(err error) string {
	var ssh *remote.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &ssh):
		err = ssh
	case errors.Is(err, proto.ErrSilent):
		err = proto.ErrSilent
	}
	return remote.Clean(err.Error())
}

// leave gives the client of a connected machine up without waiting for it.
func (m *Manager) leave(l *link) {
	l.deaf()
	m.work.Go(l.client.Leave())
}

// retire ends everything about a machine.
func (m *Manager) retire(l *link) {
	if l.attempt != nil {
		l.attempt.cancel()
		l.attempt = nil
	}
	if l.state == Connected {
		m.leave(l)
	}
	l.state, l.next = Unreachable, time.Time{}
}
