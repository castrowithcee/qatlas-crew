package machines

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

var room = api.Size{Cols: 80, Rows: 24}

// host is a machine: every connection to it reaches a new server.
type host struct {
	mu     sync.Mutex
	refuse error // instead of a server
	hangs  bool  // no answer until the attempt is given up
	slow   time.Duration
	empty  bool     // the session has no space
	lacks  []string // capabilities
	os     string   // that the server names, empty for an older one
	tries  []time.Time
	starts []bool
	server *clienttest.Server // the newest one
}

func (h *host) set(fn func(*host)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(h)
}

// attempts returns how often it was tried since the last call.
func (h *host) attempts() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := len(h.tries)
	h.tries = nil
	return n
}

func (h *host) now() *clienttest.Server {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.server
}

func (h *host) serve(t *testing.T, name string) *proto.Conn {
	setup := func(s *state.Session) { s.NewSpace(name, "") }
	if h.empty {
		setup = nil
	}
	s, conn := clienttest.StartOn(t, h.os, setup, h.lacks...)
	h.server = s
	return conn
}

// rig is a Manager among machines, all in this process, for a bubble of synctest
// with a clock of its own. A goroutine that is left at the end fails the test.
type rig struct {
	*Manager
	t      *testing.T
	layout store.Layout
	hosts  map[string]*host // by target, "" is this one
}

func newRig(t *testing.T, targets ...string) *rig {
	t.Helper()
	r := &rig{t: t, layout: store.Layout{Root: filepath.Join(t.TempDir(), "crew")}, hosts: map[string]*host{"": {}}}
	for _, target := range targets {
		r.hosts[target] = &host{}
		if _, err := remote.Add(r.layout, target, target, ""); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *rig) dial(ctx context.Context, m remote.Machine, start bool) (*proto.Conn, error) {
	h := r.hosts[m.Target]
	h.mu.Lock()
	h.tries, h.starts = append(h.tries, time.Now()), append(h.starts, start)
	refuse, hangs := h.refuse, h.hangs
	h.mu.Unlock()
	time.Sleep(h.slow)
	if hangs {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if refuse != nil {
		return nil, refuse
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.serve(r.t, "on "+m.Target), nil
}

// begin starts the Manager, with the client of this machine attached as ever.
func (r *rig) begin() *rig {
	r.t.Helper()
	own, err := client.Attach(r.hosts[""].serve(r.t, "own"), room, "/work")
	if err != nil {
		r.t.Fatal(err)
	}
	r.Manager = New(Options{Layout: r.layout, Dial: r.dial, Own: own, Size: room, Dir: "/work"})
	r.t.Cleanup(r.Close)
	r.settle()
	return r
}

// sync must never wait for a machine.
func (r *rig) sync() {
	start := time.Now()
	r.Sync()
	if took := time.Since(start); took != 0 {
		r.t.Errorf("Sync took %v", took)
	}
}

// settle lets everything happen that needs no time.
func (r *rig) settle() {
	for {
		synctest.Wait()
		select {
		case <-r.Wake():
			r.sync()
		default:
			return
		}
	}
}

// pass lets time pass.
func (r *rig) pass(d time.Duration) {
	end := time.After(d)
	for {
		select {
		case <-r.Wake():
			r.sync()
		case <-end:
			r.settle()
			return
		}
	}
}

func (r *rig) at(target string) Machine {
	r.t.Helper()
	all := r.Machines()
	i := slices.IndexFunc(all, func(m Machine) bool { return m.Target == target })
	if i < 0 {
		r.t.Fatalf("no machine %q in %v", target, all)
	}
	return all[i]
}

func (r *rig) want(target string, want State) Machine {
	r.t.Helper()
	m := r.at(target)
	if m.State != want || (m.State == Connected) != (m.Reason == "" && m.Err == nil) && m.State != Connecting {
		r.t.Fatalf("%q is in state %d because of %q, want %d", target, m.State, m.Reason, want)
	}
	return m
}

func (r *rig) choose(target string) {
	r.t.Helper()
	if err := r.Select(r.at(target).ID); err != nil {
		r.t.Fatal(err)
	}
	r.settle()
	if got := r.Selected().Target; got != target {
		r.t.Fatalf("%q is selected, want %q", got, target)
	}
}

// front fails unless target alone is in the foreground.
func (r *rig) front(target string) {
	r.t.Helper()
	for _, m := range r.Machines() {
		if m.State == Connected && (m.Client.Focused() != "") != (m.Target == target) {
			r.t.Errorf("%q looks at pane %q while %q is selected", m.Target, m.Client.Focused(), target)
		}
	}
}

func (r *rig) change(_ remote.Machine, err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
	r.pass(lookInterval)
}

func spaces(m Machine) (names []string) {
	for _, sp := range m.Client.Spaces() {
		names = append(names, sp.Name)
	}
	return names
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
