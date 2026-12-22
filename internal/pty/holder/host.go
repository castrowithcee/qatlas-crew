package holder

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// DefaultHistory is the output kept for each program.
const DefaultHistory = 2 << 20

// maxKey bounds the length of a key.
const maxKey = 256

// acceptPause is how long the host waits after a failed accept.
const acceptPause = 100 * time.Millisecond

// HostOptions configure Serve.
type HostOptions struct {
	// Starter starts the programs, pty.Native if nil.
	Starter pty.Starter
	// History is how many bytes of output are kept for each program, beside its
	// checkpoint. Zero means DefaultHistory.
	History int
	// IdleTimeout ends the host after this time without a connection and
	// without a program. A program that has ended counts until a client has
	// killed it, because its result waits for one. Zero means never.
	IdleTimeout time.Duration
	// Version is the program version clients see.
	Version string
	// Log gets no output, input or commands of programs. Nil discards.
	Log *slog.Logger
}

type host struct {
	opts HostOptions
	log  *slog.Logger
	quit chan struct{} // closed when the host should end

	mu        sync.Mutex
	programs  map[string]*program // nil while one starts
	order     []*program
	conns     map[*conn]struct{}
	stopping  bool
	idle      *time.Timer // nil without a timeout
	idleSince time.Time

	quitOnce sync.Once
	killOnce sync.Once
	starts   sync.WaitGroup
	work     sync.WaitGroup // connections
}

// Serve holds programs for the clients of l until a client stops it, ctx ends,
// it has been idle for the timeout or l is closed. Then it kills all programs,
// closes l and all connections and returns.
func Serve(ctx context.Context, l proto.Listener, opts HostOptions) error {
	if opts.Starter == nil {
		opts.Starter = pty.Native{}
	}
	if opts.History <= 0 {
		opts.History = DefaultHistory
	}
	h := &host{
		opts: opts, log: opts.Log, quit: make(chan struct{}),
		programs: map[string]*program{}, conns: map[*conn]struct{}{},
	}
	if h.log == nil {
		h.log = slog.New(slog.DiscardHandler)
	}
	if opts.IdleTimeout > 0 {
		h.mu.Lock()
		h.idleSince = time.Now()
		h.idle = time.AfterFunc(opts.IdleTimeout, h.idleOver)
		h.mu.Unlock()
		defer h.idle.Stop()
	}
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		h.accept(l)
	}()
	select {
	case <-h.quit:
	case <-ctx.Done():
		h.leave()
	}
	h.killAll()
	err := l.Close()
	h.mu.Lock()
	for c := range h.conns {
		c.close()
	}
	h.mu.Unlock()
	<-accepted
	h.work.Wait()
	if errors.Is(err, net.ErrClosed) {
		err = nil
	}
	return err
}

func (h *host) leave() { h.quitOnce.Do(func() { close(h.quit) }) }

// accept serves connections. A failure must not cost the programs, so only a
// closed listener ends the host.
func (h *host) accept(l proto.Listener) {
	for {
		rw, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			h.leave()
			return
		}
		if err != nil {
			h.log.Warn("accepting a connection failed", "err", err)
			select {
			case <-h.quit:
				return
			case <-time.After(acceptPause):
			}
			continue
		}
		h.admit(rw)
	}
}

func (h *host) admit(rw io.ReadWriteCloser) {
	c := &conn{rw: rw}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopping {
		c.close()
		return
	}
	h.conns[c] = struct{}{}
	h.checkIdle()
	h.work.Go(func() {
		defer h.dismiss(c)
		h.guard(c, func() { serveConn(h, c) })
	})
}

func (h *host) dismiss(c *conn) {
	c.close()
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.conns, c)
	h.checkIdle()
}

// guard runs fn. A fault in the service of one connection ends only that and
// not the programs of all others.
func (h *host) guard(c *conn, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			h.log.Error("recovered", "panic", fmt.Sprintf("%T", r), "stack", string(debug.Stack()))
			c.close()
		}
	}()
	fn()
}

// checkIdle starts or stops the idle timer. The caller holds h.mu.
func (h *host) checkIdle() {
	if h.idle == nil {
		return
	}
	if len(h.conns) == 0 && len(h.programs) == 0 {
		h.idleSince = time.Now()
		h.idle.Reset(h.opts.IdleTimeout)
		return
	}
	h.idle.Stop()
}

func (h *host) idleOver() {
	h.mu.Lock()
	defer h.mu.Unlock()
	// A stopped timer may have fired already.
	if len(h.conns) > 0 || len(h.programs) > 0 || time.Since(h.idleSince) < h.opts.IdleTimeout {
		return
	}
	h.stopping = true
	h.log.Info("idle")
	h.leave()
}

// killAll ends all programs and lets no new one start. Every caller waits
// until none is left.
func (h *host) killAll() {
	h.killOnce.Do(func() {
		h.mu.Lock()
		h.stopping = true
		h.mu.Unlock()
		h.starts.Wait() // a program that is just starting ends itself
		h.mu.Lock()
		programs := slices.Clone(h.order)
		h.mu.Unlock()
		var all sync.WaitGroup
		for _, p := range programs {
			all.Go(func() {
				if err := p.kill(); err != nil {
					h.log.Warn("ending a program failed", "key", p.key, "err", err)
				}
			})
		}
		all.Wait()
	})
}

// start starts a program and attaches s to it.
func (h *host) start(key string, opts pty.Options, s *session) (*program, error) {
	if key == "" || len(key) > maxKey {
		return nil, errors.New("holder: invalid key")
	}
	h.mu.Lock()
	_, used := h.programs[key]
	switch {
	case h.stopping:
		h.mu.Unlock()
		return nil, ErrStopping
	case used:
		h.mu.Unlock()
		return nil, ErrKeyInUse
	}
	h.programs[key] = nil
	h.starts.Add(1)
	h.mu.Unlock()
	defer h.starts.Done()

	term, err := h.launch(opts)
	h.mu.Lock()
	stopping := h.stopping
	if err != nil || stopping {
		delete(h.programs, key)
		h.checkIdle()
		h.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, errors.Join(ErrStopping, term.Kill())
	}
	p := newProgram(key, term, h.opts.History, opts.Size, s)
	h.programs[key] = p
	h.order = append(h.order, p)
	h.mu.Unlock()
	h.log.Info("program started", "key", key)
	return p, nil
}

// launch turns a panic of the starter into an error, so that the key does not
// stay reserved.
func (h *host) launch(opts pty.Options) (term pty.Terminal, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("holder: starting the program failed: %v", r)
		}
	}()
	return h.opts.Starter.Start(opts)
}

func (h *host) find(key string) (*program, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p := h.programs[key]; p != nil {
		return p, nil
	}
	return nil, ErrNoProgram
}

func (h *host) list() []wireProgram {
	h.mu.Lock()
	programs := slices.Clone(h.order)
	h.mu.Unlock()
	var out []wireProgram
	for _, p := range programs {
		out = append(out, wireProgram{Key: p.key, Exit: p.result()})
	}
	return out
}

// forget removes a program that has been killed.
func (h *host) forget(p *program) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.programs[p.key] != p {
		return // killed twice, and the key may have a new program
	}
	delete(h.programs, p.key)
	h.order = slices.DeleteFunc(h.order, func(q *program) bool { return q == p })
	h.checkIdle()
	h.log.Info("program ended", "key", p.key)
}
