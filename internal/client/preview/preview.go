// Package preview runs the one preview of a client: a web server on this machine that shows a folder of any machine in
// a browser. The server, its keys and what a page may do are those of qatlas-kit; what it serves is read by remotefs,
// on a connection of its own and never with the rights of root.
//
// A Runner starts the preview, replaces it and ends it. Finding the folder, connecting and reading happen outside of
// the caller's goroutine. The newest Start wins, and nothing is left of one that was replaced.
package preview

import (
	"context"
	"errors"
	"fmt"
	"sync"

	kit "github.com/castrowithcee/qatlas-kit/preview"

	"github.com/castrowithcee/qatlas-crew/internal/client/remotefs"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// Besides these, the error of a Result matches transfer.ErrLost, transfer.ErrOutdated, fs.ErrNotExist or
// fs.ErrPermission.
var (
	// ErrReplaced means that a later Start or Stop came first.
	ErrReplaced = errors.New("another preview was started, or it was stopped")
	// ErrPort means that the port cannot be used, and ErrTaken, which then matches too, that something else has it.
	ErrPort  = errors.New("the port cannot be used")
	ErrTaken = kit.ErrPortInUse
	// ErrHidden means that the server shows no file of this name.
	ErrHidden = kit.ErrPath
)

// Order is a file to show.
type Order struct {
	From   transfer.Place // the machine of the file, At is not used
	Folder string         // of the file, absolute and as its machine writes it
	File   string         // the name of the file in it
	Safe   bool           // without scripts and Internet
	Alone  bool           // serves Folder also where a git project is around it
	Port   int            // 0 for a free one
	// Show opens an address in the browser. It is nil where none can be reached.
	Show func(address string) error
}

// Result is what became of an Order.
type Result struct {
	Page  *Page // nil with Err
	Shown bool  // the browser was started
	Err   error
}

// Page is a file of a running preview.
type Page struct {
	runner *Runner
	of     *running
	name   string
}

// Address returns a new address, which is a secret and works once.
func (p *Page) Address() string {
	address, _ := p.of.server.URL(p.name) // it was asked for before
	return address
}

// Forward is the line for ~/.ssh/config that brings the preview to the computer of the user.
func (p *Page) Forward() string { return p.of.server.LocalForward() }

// Live reports that the preview still runs.
func (p *Page) Live() bool {
	p.runner.mu.Lock()
	defer p.runner.mu.Unlock()
	return p.runner.now == p.of
}

// kind is what one server shows. Another one takes its place for anything else.
type kind struct {
	machine, folder string
	safe            bool
	port            int
}

type running struct {
	kind
	file   string // the newest one that was asked for
	server *kit.Server
	files  *remotefs.FS
	cancel context.CancelFunc
}

type attempt struct {
	shown  Shown
	cancel context.CancelFunc
}

// Runner has at most one preview. The zero value is ready.
type Runner struct {
	mu   sync.Mutex
	next *attempt // nil unless one starts
	now  *running // nil unless one runs
	work sync.WaitGroup
}

// Start shows a file, in the running preview if that has the same folder and view. The channel gets one result.
func (r *Runner) Start(o Order) <-chan Result {
	ctx, cancel := context.WithCancel(context.Background())
	a := &attempt{Shown{o.From.Machine, o.File, o.Safe}, cancel}
	r.mu.Lock()
	r.giveUp()
	r.next = a
	r.mu.Unlock()
	out := make(chan Result, 1)
	r.work.Go(func() {
		found, err := find(ctx, o)
		page, err := r.install(a, o, found, err)
		res := Result{Page: page, Err: err}
		if err == nil && o.Show != nil && page.Live() {
			res.Shown = o.Show(page.Address()) == nil
		}
		out <- res
	})
	return out
}

// install puts what was found in the place of the running preview, unless a is no longer the newest attempt.
func (r *Runner) install(a *attempt, o Order, found folder, err error) (*Page, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run := &running{kind: kind{o.From.Machine, found.path, o.Safe, o.Port}, file: o.File, files: found.files, cancel: a.cancel}
	switch {
	case r.next != a:
		r.drop(run)
		return nil, ErrReplaced
	case err != nil:
		r.next = nil
		r.drop(run)
		return nil, err
	}
	r.next = nil
	if r.now != nil && r.now.kind == run.kind {
		r.drop(run)
		page, err := r.page(r.now, found.name)
		if err == nil {
			r.now.file = o.File
		}
		return page, err
	}
	r.end() // first, the new one may want the same port
	view := kit.Normal
	if o.Safe {
		view = kit.Safe
	}
	if run.server, err = kit.Listen(kit.Options{Files: found.files, View: view, Port: o.Port}); err != nil {
		r.drop(run)
		return nil, fmt.Errorf("%w: %w", ErrPort, err)
	}
	page, err := r.page(run, found.name)
	if err != nil {
		_ = run.server.Close()
		r.drop(run)
		return nil, err
	}
	r.now = run
	r.work.Go(func() { _ = run.server.Serve(context.Background()) }) // until it is closed
	return page, nil
}

func (r *Runner) page(of *running, name string) (*Page, error) {
	if _, err := of.server.URL(name); err != nil {
		return nil, err
	}
	return &Page{r, of, name}, nil
}

// drop closes the connection of a preview without waiting for it.
func (r *Runner) drop(run *running) {
	run.cancel()
	if run.files != nil {
		r.work.Go(func() { _ = run.files.Close() })
	}
}

// giveUp ends the attempt under way.
func (r *Runner) giveUp() {
	if r.next != nil {
		r.next.cancel()
		r.next = nil
	}
}

// end ends the running preview.
func (r *Runner) end() {
	if r.now != nil {
		_ = r.now.server.Close()
		r.drop(r.now)
		r.now = nil
	}
}

// Stop ends the preview, also one that only starts. Its port is free when it returns, whatever pages are open.
func (r *Runner) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.giveUp()
	r.end()
}

// Close is Stop, and waits until no connection is left. There is no Start after it.
func (r *Runner) Close() {
	r.Stop()
	r.work.Wait()
}

// Shown names what a preview shows, or is about to show.
type Shown struct {
	Machine, File string
	Safe          bool
}

// Current is the file of the running preview, else that of the one that starts. It is false if there is none.
func (r *Runner) Current() (Shown, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.now != nil:
		return Shown{r.now.machine, r.now.file, r.now.safe}, true
	case r.next != nil:
		return r.next.shown, true
	}
	return Shown{}, false
}

// Machines lists those whose files are or will be shown, none if there is no preview.
func (r *Runner) Machines() (out []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.now != nil {
		out = append(out, r.now.machine)
	}
	if r.next != nil {
		out = append(out, r.next.shown.Machine)
	}
	return out
}
