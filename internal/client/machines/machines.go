// Package machines keeps a client connected to this machine and to all enabled
// saved ones at the same time. The user looks at one of them, the selected one.
// The others go on in the background: their spaces and agents stay current, but
// they send no screens.
//
// Like a client.Client, a Manager belongs to one goroutine, usually that of the
// user interface. It waits for Wake and then calls Sync, which never waits for a
// machine. Every machine has a client of its own, so that nothing one of them
// sends reaches another, and ids of spaces, tabs and panes mean something only
// together with their client.
//
// When to try again and what waking up changes follows herdr
// (src/client/endpoint/supervisor.rs, health.rs, registry.rs,
// src/client/catalog_reload.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.
package machines

import (
	"context"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// Own is the id of this machine.
const Own = ""

// State is how the connection to a machine stands.
type State int

const (
	// Connecting is the first attempt, or one a person asked for. Later ones
	// leave the state as it is.
	Connecting State = iota
	Connected
	// LoginNeeded means that ssh needs a person, for a password or a host key.
	// Nothing is tried until Select or Reconnect.
	LoginNeeded
	// Unreachable machines are tried again and again, less and less often.
	Unreachable
	// Outdated means that qcrew there is missing, too old or too new. Nothing is
	// tried until Select or Reconnect.
	Outdated
)

// Machine is how a machine stands.
type Machine struct {
	remote.Machine // zero for this one
	State          State
	// Reason is why there is no connection, empty while Connected. It is fit for
	// a terminal and may have several lines. Err is the error behind it.
	Reason string
	Err    error
	// Client is the newest connection, nil before the first one. After its end it
	// still tells what it knew last, screens included, and sends nothing. A new
	// connection comes with a new client, which knows nothing of what was told to
	// the one before, such as colors or whether the terminal has the focus. Call
	// neither its Sync nor its Close, and do not wait for its Wake.
	Client *client.Client
}

// Dial connects to the server of a machine, the zero Machine for this one. It
// must never ask for anything. Without start it starts no server that does not
// run. It has to return soon after ctx has ended.
type Dial func(ctx context.Context, m remote.Machine, start bool) (*proto.Conn, error)

// Options are what a Manager starts with.
type Options struct {
	Layout store.Layout
	Dial   Dial
	// DialExtra opens the connections of Extra. It is always called without start.
	DialExtra Dial
	// Own is the client of this machine. It belongs to the Manager from now on.
	// Dir and Env are what it was attached with, and Size what every machine gets.
	Own  *client.Client
	Size api.Size
	Dir  string
	Env  []api.ClientEnv
}

// Manager holds one connection per machine.
type Manager struct {
	o      Options
	ctx    context.Context // ends with Close
	cancel context.CancelFunc
	wake   chan struct{} // capacity 1
	work   sync.WaitGroup

	links    []*link // this machine first, then as in the directory
	saved    []remote.Machine
	selected *link
	trouble  error // with the directory
	recovery recovery

	mu    sync.Mutex
	inbox []func() // from other goroutines, for Sync
}

// New starts to connect to all enabled machines and selects the one the user
// looked at last. Unless one is saved, it does nothing but look out for one.
func New(o Options) *Manager {
	m := &Manager{o: o, wake: make(chan struct{}, 1)}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	own := &link{}
	m.links, m.selected = []*link{own}, own
	own.connected(m, o.Own, true, o.Size)

	watch := &remote.Watch{Layout: o.Layout}
	all, _, err := watch.Machines()
	m.trouble = err
	m.apply(all)
	if id, err := o.Layout.SelectedMachine(); err == nil && id != Own {
		if l := m.find(id); l != nil {
			m.show(l)
		}
	}
	m.work.Go(func() { m.lookOut(watch, err) })
	return m
}

// Wake gets a value when Sync has something to do, after which anything about
// any machine may be different.
func (m *Manager) Wake() <-chan struct{} { return m.wake }

func (m *Manager) poke() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// post lets the next Sync run fn.
func (m *Manager) post(fn func()) {
	m.mu.Lock()
	m.inbox = append(m.inbox, fn)
	m.mu.Unlock()
	m.poke()
}

// receive runs what was posted and reports whether there was anything.
func (m *Manager) receive() bool {
	m.mu.Lock()
	inbox := m.inbox
	m.inbox = nil
	m.mu.Unlock()
	for _, fn := range inbox {
		fn()
	}
	return len(inbox) > 0
}

// Sync takes in what has arrived from all machines, notices which are gone or
// back, and tries again where it is time to.
func (m *Manager) Sync() {
	m.receive()
	for _, l := range m.links {
		if l.state != Connected {
			continue
		}
		if err := l.client.Sync(); err != nil && l.state == Connected {
			m.lost(l, err)
		}
	}
	for _, l := range m.links {
		if l.due() {
			m.start(l)
		}
	}
}

// Machines returns this machine and all enabled saved ones, in the order they
// were added.
func (m *Manager) Machines() []Machine {
	out := make([]Machine, len(m.links))
	for i, l := range m.links {
		out[i] = l.machine()
	}
	return out
}

// Saved returns all saved machines, also those that are switched off, in the order
// they were added.
func (m *Manager) Saved() []remote.Machine { return slices.Clone(m.saved) }

// Selected returns the machine the user looks at. If it was removed or disabled,
// that is this one.
func (m *Manager) Selected() Machine { return m.selected.machine() }

// Trouble is why the saved machines cannot be read, nil if they can. Those known
// before stay.
func (m *Manager) Trouble() error { return m.trouble }

// Select makes a machine the one the user looks at, and remembers it for the
// next start. It need not be connected, and is tried at once then.
func (m *Manager) Select(id string) error {
	l := m.find(id)
	if l == nil {
		return remote.ErrUnknownMachine
	}
	l.asked = true
	m.show(l)
	_ = m.o.Layout.SelectMachine(id) // all that is lost is the place at the next start
	return nil
}

// Reconnect tries a machine that is not connected at once.
func (m *Manager) Reconnect(id string) error {
	l := m.find(id)
	if l == nil {
		return remote.ErrUnknownMachine
	}
	l.asked = true
	m.retry(l)
	return nil
}

// Renew connects a machine anew, which replaces a server there that is older than the program installed.
func (m *Manager) Renew(id string) error {
	l := m.find(id)
	if l == nil {
		return remote.ErrUnknownMachine
	}
	if l.state == Connected {
		m.leave(l)
		l.state = Unreachable
	}
	return m.Reconnect(id)
}

// Work runs fn beside the goroutine of the Manager. What fn tells runs with the
// next Sync, but not after stop. Both stop and Close end ctx, and Close waits for
// fn. Call stop only from the goroutine of the Manager.
func (m *Manager) Work(fn func(ctx context.Context, tell func(func()))) (stop func()) {
	ctx, cancel := context.WithCancel(m.ctx)
	stopped := false
	m.work.Go(func() {
		defer cancel()
		fn(ctx, func(told func()) {
			m.post(func() {
				if !stopped && m.ctx.Err() == nil {
					told()
				}
			})
		})
	})
	return func() {
		stopped = true
		cancel()
	}
}

// Resize tells the machines how much room the panes have: the selected one at
// once, the others when they are selected.
func (m *Manager) Resize(size api.Size) {
	m.o.Size = size
	m.place(m.selected)
}

// Close detaches from all machines, whose sessions go on. It returns when no
// goroutine and no ssh is left, which takes a few seconds if a machine hangs.
func (m *Manager) Close() {
	m.cancel()
	for _, l := range m.links {
		m.retire(l)
	}
	m.work.Wait()
	for m.receive() { // connections that came too late
		m.work.Wait()
	}
}

func (m *Manager) find(id string) *link {
	i := slices.IndexFunc(m.links, func(l *link) bool { return l.saved.ID == id })
	if i < 0 {
		return nil
	}
	return m.links[i]
}

// show selects l.
func (m *Manager) show(l *link) {
	before := m.selected
	m.selected = l
	m.place(before)
	m.place(l)
	m.retry(l)
}

// apply takes over the directory of saved machines.
func (m *Manager) apply(all []remote.Machine) {
	if m.ctx.Err() != nil {
		return
	}
	m.saved = all
	before := m.links
	m.links = before[:1:1]
	for _, one := range all {
		if !one.Enabled {
			continue
		}
		i := slices.IndexFunc(before, func(l *link) bool { return l.saved.ID == one.ID })
		if i >= 0 && before[i].saved.Target == one.Target && before[i].saved.SSHConfig == one.SSHConfig &&
			before[i].saved.Session == one.Session {
			before[i].saved = one // it may have another name
			m.links = append(m.links, before[i])
			continue
		}
		l := &link{saved: one}
		if i >= 0 && m.selected == before[i] {
			m.selected = l
		}
		m.links = append(m.links, l)
		m.retry(l)
	}
	for _, l := range before {
		if !slices.Contains(m.links, l) {
			m.retire(l)
		}
	}
	if !slices.Contains(m.links, m.selected) {
		m.selected = m.links[0]
		m.show(m.selected)
	}
}
