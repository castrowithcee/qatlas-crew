// Package transfer copies files and folders between machines: from one through this client to the other. Within one
// machine they go the same way only if its server is too old to copy them by itself, see WorkWithin. Everything for a
// machine goes over one connection of its own, which is opened when a transfer needs it and closed after the last one.
//
// A transfer is a job of a Manager. The user interface starts, stops and repeats jobs, answers what to do with names
// that are taken, and reads how all of them stand whenever Wake gets a value. Unlike a client.Client, a Manager may be
// used from any goroutine, and nothing but Close waits.
package transfer

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// State is how a job stands.
type State int

const (
	// Preparing is when names are checked and the source is listed. The totals still grow.
	Preparing State = iota
	// Asking waits for Answer.
	Asking
	Copying
	// Packing is when the machine packs or unpacks.
	Packing
	// Done is also a job of which some entries failed, see Job.Problems.
	Done
	Stopped
	// Failed is a job that could not go on, see Job.Err.
	Failed
)

// Over reports whether nothing goes on any more. Such a job can be repeated or removed.
func (s State) Over() bool { return s >= Done }

// Choice is what to do with the names that are taken.
type Choice int

const (
	// KeepBoth gives the new entry another name.
	KeepBoth Choice = iota
	// Replace replaces files and links and joins folders.
	Replace
	Skip
)

// Place is a folder of a machine.
type Place struct {
	// Machine is the id of the machine. Places with the same one share a connection.
	Machine string
	// Name of the machine for the texts of errors.
	Name string
	At   api.FilesAt
	// Open connects to the machine. It must never ask for anything, and return soon after ctx has ended.
	Open func(ctx context.Context) (Side, error)
}

// Order says what to copy: Paths below the root of From.At into the folder To.At. From.At.Path is not used.
type Order struct {
	From, To Place
	Paths    []string
	// Move removes the originals once their copies are complete. Both places have the same machine and root, on file
	// systems of its own, and the machine copies by itself.
	Move bool
	Work Work
	// Sudo is for a WorkWithin that goes on with something the user has opened sudo for.
	Sudo bool
	// Name and Format are those of the archive of WorkPack and WorkZip.
	Name, Format string
}

// Taken is an entry whose name is taken at the target.
type Taken struct {
	Name string
	Kind string // of what is there, one of the api.FileKind constants
}

// Problem is an entry that was not copied. The texts are partly from the machines, so they are untrusted.
type Problem struct {
	Path   string // below the root of the source
	Reason string
	// LeftOut says that such an entry is never copied: a socket, a pipe or a device.
	LeftOut bool
}

// Job is how a transfer stands.
type Job struct {
	ID    int
	Order Order
	State State
	Taken []Taken // only while Asking
	// Names are those of the entries at the target, once they are settled, without what is skipped.
	Names []string
	// Entries and Bytes are all there is to copy, with what an earlier try has done.
	Entries, EntriesDone int
	Bytes, BytesDone     int64
	// Problems are the first ones, and Trouble is how many entries were not copied.
	Problems []Problem
	Trouble  int
	Err      error // why it Failed
	// Moved are the paths of an Order that Move has brought to the target completely.
	Moved []Moved
	// MadeRoot and Made name the archive or folder of a WorkPack or WorkUnpack that is Done.
	MadeRoot, Made string
	// Unread is how many entries could not be read, so that no archive was made. Leftover says that a temporary
	// folder could not be removed there.
	Unread   int
	Leftover bool
	// Undo names what a WorkWithin that is over has done, for files.undo on the connection of its last try, "" for
	// nothing. A later try keeps the name. Replaced says that names that were taken were to be replaced.
	Undo     string
	Replaced bool
	// Sudo says that the last try of a WorkWithin could use sudo, and NoRights that something is left which only lacks
	// the rights, so that RetryWithSudo may do it.
	Sudo, NoRights bool
}

// Error is why a machine ended a job.
type Error struct {
	Machine string // its id
	Name    string
	Err     error
}

func (e *Error) Error() string { return e.Name + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

const (
	// maxProblems bounds what is kept of the entries that failed.
	maxProblems = 1000
	// wakeEvery bounds how often progress alone wakes the user interface.
	wakeEvery = 100 * time.Millisecond
)

// ErrTooMuch refuses to copy more entries than can be kept in memory.
var ErrTooMuch = errors.New("too many files and folders at a time")

var (
	errAnswer = errors.New("an answer that makes no sense")
	errEmpty  = errors.New("nothing to copy")
)

// Manager holds the jobs and the connections they share.
type Manager struct {
	ctx    context.Context // ends with Close
	cancel context.CancelFunc
	work   sync.WaitGroup
	wake   chan struct{} // capacity 1
	memory chan struct{} // one is held for each part, see maxParts
	open   chan struct{} // one is held for each larger file, see maxOpen

	requests []Request // guarded by mu, see Requests

	mu    sync.Mutex
	last  int
	jobs  []*job
	links map[string]*link
	woke  time.Time
}

// New returns a Manager without jobs or connections.
func New() *Manager {
	m := &Manager{wake: make(chan struct{}, 1), memory: make(chan struct{}, maxParts),
		open: make(chan struct{}, maxOpen), links: map[string]*link{}}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	return m
}

// Wake gets a value when a job stands differently.
func (m *Manager) Wake() <-chan struct{} { return m.wake }

// Close stops everything and waits until no connection is left.
func (m *Manager) Close() {
	m.mu.Lock() // no job starts after this
	m.cancel()
	m.mu.Unlock()
	m.work.Wait()
}

// Jobs returns all jobs, the oldest first.
func (m *Manager) Jobs() []Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Job, len(m.jobs))
	for i, j := range m.jobs {
		out[i] = j.Job
		out[i].Problems, out[i].Moved = slices.Clone(j.Problems), slices.Clone(j.Moved)
	}
	return out
}

// Start begins a job and returns its id.
func (m *Manager) Start(o Order) (id int) {
	var below []string
	o.Paths, below = uncovered(o.Paths)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last++
	j := &job{Job: Job{ID: m.last, Order: o, Sudo: o.Sudo}, asked: o, m: m, below: below, done: map[key]bool{}, moves: map[key]api.TransferMoved{}, former: map[key]string{}, answer: make(chan Choice, 1)}
	m.jobs = append(m.jobs, j)
	m.begin(j)
	return j.ID
}

// begin runs j. The caller holds mu.
func (m *Manager) begin(j *job) {
	j.State, j.Err, j.Taken = Preparing, nil, nil
	j.Entries, j.EntriesDone, j.Bytes, j.BytesDone, j.Problems, j.Trouble = 0, 0, 0, 0, nil, 0
	j.Moved = nil
	j.MadeRoot, j.Made, j.Unread, j.Leftover, j.dropped, j.NoRights = "", "", 0, false, false, false
	if j.rest == "" { // else what is there can still be undone if this try does not even begin
		j.Undo = ""
	}
	if j.Order.Work != WorkCopy { // the archive of an earlier try is gone, so everything is done anew
		j.Order, j.items, j.tried, j.source, j.target = j.asked, nil, false, api.FilesAt{}, api.FilesAt{}
		if j.Order.Paths = slices.Clone(j.asked.Paths); j.rest == "" {
			j.Names = nil
		}
		j.done, j.moves, j.former = map[key]bool{}, map[key]api.TransferMoved{}, map[key]string{}
	}
	select { // an answer to a try that was stopped
	case <-j.answer:
	default:
	}
	ctx, stop := context.WithCancel(m.ctx)
	j.stop = stop
	if m.ctx.Err() != nil {
		j.State = Stopped
		return
	}
	m.work.Go(func() {
		defer stop()
		err := j.run(ctx)
		j.change(func() {
			switch {
			case err == nil:
				j.State = Done
			case ctx.Err() != nil:
				j.State = Stopped
			default:
				j.State, j.Err = Failed, err
			}
		})
	})
	m.poke()
}

// poke wakes the user interface. The caller holds mu.
func (m *Manager) poke() {
	m.woke = time.Now()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// with runs fn for the job id, if there is one.
func (m *Manager) with(id int, fn func(*job)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := slices.IndexFunc(m.jobs, func(j *job) bool { return j.ID == id }); i >= 0 {
		fn(m.jobs[i])
	}
}

// Answer says what to do with all the names that are taken, for a job that is Asking.
func (m *Manager) Answer(id int, c Choice) {
	m.with(id, func(j *job) {
		if j.State == Asking {
			j.State, j.Taken = Preparing, nil
			j.answer <- c
			m.poke()
		}
	})
}

// Stop ends a job. What is copied completely stays, and nothing else.
func (m *Manager) Stop(id int) { m.with(id, func(j *job) { j.stop() }) }

// Retry repeats a job that is over. What it has copied already is not copied again, and the answer about names that
// were taken still holds.
func (m *Manager) Retry(id int) { m.retry(id, false) }

// RetryWithSudo is Retry for a WorkWithin whose machine may use the sudo of the connection that asks.
func (m *Manager) RetryWithSudo(id int) { m.retry(id, true) }

func (m *Manager) retry(id int, sudo bool) {
	m.with(id, func(j *job) {
		if j.State.Over() {
			j.Sudo = sudo
			m.begin(j)
		}
	})
}

// Remove forgets a job that is over.
func (m *Manager) Remove(id int) {
	m.with(id, func(j *job) {
		if j.State.Over() {
			m.jobs = slices.DeleteFunc(m.jobs, func(one *job) bool { return one == j })
			m.forget(j)
			m.poke()
		}
	})
}

// link is the connection to a machine, for all jobs that use it.
type link struct {
	Side
	err    error
	ready  chan struct{} // closed when Side or err is set
	cancel context.CancelFunc
	users  int // guarded by Manager.mu
}

// join returns the connection to the machine of p, which leave gives back.
func (m *Manager) join(ctx context.Context, p Place) (*link, error) {
	m.mu.Lock()
	l := m.links[p.Machine]
	if l == nil {
		dial, cancel := context.WithCancel(m.ctx)
		l = &link{ready: make(chan struct{}), cancel: cancel}
		m.links[p.Machine] = l
		m.work.Go(func() {
			l.Side, l.err = p.Open(dial)
			close(l.ready)
		})
	}
	l.users++
	m.mu.Unlock()
	select {
	case <-l.ready:
	case <-ctx.Done():
		m.leave(p, l)
		return nil, ctx.Err()
	}
	if l.err != nil {
		m.leave(p, l)
		return nil, &Error{Machine: p.Machine, Name: p.Name, Err: l.err}
	}
	return l, nil
}

func (m *Manager) leave(p Place, l *link) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if l.users--; l.users > 0 {
		return
	}
	delete(m.links, p.Machine)
	l.cancel()
	m.work.Go(func() {
		if <-l.ready; l.err == nil {
			_ = l.Close()
		}
	})
}
