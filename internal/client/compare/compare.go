// Package compare compares two folders, or two files, of the same or of two machines through this client. It only
// reads, never with the rights of root, and has each machine compute the checksums of its own files, so contents are
// transferred only for Content. Each machine gets a connection of its own, so keys and screens do not wait.
package compare

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
	"github.com/castrowithcee/qatlas-kit/treediff"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

var (
	// ErrOutdated means that the server of a machine cannot compare yet.
	ErrOutdated = errors.New("the server there needs a newer version of qcrew to compare files")
	// ErrKinds means that one side is a folder and the other one is not.
	ErrKinds = errors.New("a folder can only be compared with a folder")
	// ErrTooLarge means that a file is too large for Content.
	ErrTooLarge = errors.New("the file is too large to show its differences")
)

// MaxContent is the largest file that Content reads.
const MaxContent = files.MaxRead

// Error is about one of the two sides. It matches transfer.ErrLost, ErrOutdated and the errors of package fsys.
type Error struct {
	Side    int // treediff.Left or treediff.Right
	Machine string
	Name    string
	Err     error
}

func (e *Error) Error() string { return e.Name + ": " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// State is how a comparison stands.
type State int

const (
	// Reading lists the folders. The counts still grow.
	Reading State = iota
	// Checking compares the content of files of the same size with other times.
	Checking
	Done
	// Stopped and Failed keep what was found until then.
	Stopped
	Failed
)

// Over reports whether nothing goes on any more.
func (s State) Over() bool { return s >= Done }

// Status is how far a comparison is.
type Status struct {
	State State
	// Counts holds how many entries there are by treediff.State.
	Counts [6]int
	// Share is how much of the content Checking has read, from 0 to 1.
	Share float64
	Err   error // why it Failed
}

const wakeEvery = 100 * time.Millisecond

// Comparison is one comparison. Its methods may be called from any goroutine.
type Comparison struct {
	places [2]transfer.Place
	cancel context.CancelFunc
	wake   chan struct{} // capacity 1
	over   chan struct{} // closed once the connections are closed

	mu    sync.Mutex
	state State
	err   error
	views [2]view // their hosts are closed once it is over
	diff  *treediff.Comparison
	// entries are those of diff, taken over once it has read, sorted by path.
	entries  []treediff.Entry
	counts   [6]int
	progress jobs.Progress
	bytes    int64
}

// Start compares left with right. At.Root and At.Path of a place name a folder or a file on its machine, and the Open
// of a place must be as transfer.Place says.
func Start(left, right transfer.Place) *Comparison {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Comparison{places: [2]transfer.Place{left, right}, cancel: cancel,
		wake: make(chan struct{}, 1), over: make(chan struct{})}
	go c.work(ctx)
	return c
}

// Wake gets a value when the comparison stands differently.
func (c *Comparison) Wake() <-chan struct{} { return c.wake }

// Stop ends the comparison and waits until its connections are closed, which also ends the work on the machines.
func (c *Comparison) Stop() {
	c.cancel()
	<-c.over
}

// Status returns how far the comparison is.
func (c *Comparison) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Status{State: c.state, Counts: c.counts, Err: c.err}
	if c.entries == nil && c.diff != nil {
		s.Counts = c.diff.Status().Counts
		s.Counts[treediff.Same] = 0 // nothing is checked for being readable yet
	}
	if c.bytes > 0 {
		s.Share = min(float64(c.progress.Done())/float64(c.bytes), 1)
	}
	return s
}

// Entries returns the entries with one of the states by path, up to limit of them, and how many there are. Their
// paths are relative to both folders, with "/" between the names; the one of two files is the name of the left one.
func (c *Comparison) Entries(limit int, of ...treediff.State) (some []treediff.Entry, total int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		if c.diff == nil {
			return nil, 0
		}
		unsure := slices.DeleteFunc(slices.Clone(of), func(s treediff.State) bool { return s == treediff.Same })
		return c.diff.Entries(limit, unsure...)
	}
	return filtered(c.entries, limit, of)
}

func (c *Comparison) work(ctx context.Context) {
	ticks := time.NewTicker(wakeEvery)
	defer ticks.Stop()
	done := make(chan error, 1)
	go func() { done <- c.run(ctx) }()
	for {
		select {
		case <-ticks.C:
			c.poke()
		case err := <-done:
			c.mu.Lock()
			switch {
			case ctx.Err() != nil:
				c.state = Stopped
			case err != nil:
				c.state, c.err = Failed, err
			default:
				c.state = Done
			}
			c.mu.Unlock()
			c.cancel()
			close(c.over)
			c.poke()
			return
		}
	}
}

func (c *Comparison) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Comparison) failure(side int, err error) error {
	return &Error{Side: side, Machine: c.places[side].Machine, Name: c.places[side].Name, Err: err}
}

func (c *Comparison) run(ctx context.Context) error {
	views, leave, err := c.join(ctx)
	if err != nil {
		return err
	}
	defer leave()
	diff := treediff.New(treediff.Side{Files: &views[0], Root: "/"}, treediff.Side{Files: &views[1], Root: "/"})
	c.mu.Lock()
	c.diff, c.views = diff, views
	c.mu.Unlock()
	if err := diff.Read(ctx); err != nil {
		var side *treediff.Error
		if errors.As(err, &side) {
			return c.failure(side.Side, side.Err)
		}
		return err
	}
	return c.check(ctx, views)
}

// connect opens the machine of p and makes sure that it can compare.
func connect(ctx context.Context, p transfer.Place) (host, error) {
	side, err := p.Open(ctx)
	if errors.Is(err, transfer.ErrOutdated) {
		return nil, ErrOutdated
	}
	if err != nil {
		return nil, fmt.Errorf("%w (%w)", transfer.ErrLost, err)
	}
	h, ok := side.(host)
	if old, asks := side.(interface{ CanCompare() bool }); !ok || asks && !old.CanCompare() {
		_ = side.Close()
		return nil, ErrOutdated
	}
	return h, nil
}

// join connects to both machines, once if they are the same, and finds out what is to be compared there.
func (c *Comparison) join(ctx context.Context) (views [2]view, leave func(), err error) {
	var hosts []host
	leave = func() {
		for _, h := range hosts {
			_ = h.Close()
		}
	}
	defer func() {
		if err != nil {
			leave()
		}
	}()
	for i, p := range c.places {
		if i == 1 && p.Machine == c.places[0].Machine {
			views[i].host = views[0].host
		} else {
			h, err := connect(ctx, p)
			if err != nil {
				return views, leave, c.failure(i, err)
			}
			hosts, views[i].host = append(hosts, h), h
		}
		if err := views[i].look(ctx, p.At); err != nil {
			return views, leave, c.failure(i, err)
		}
	}
	if (views[0].file == "") != (views[1].file == "") {
		return views, leave, ErrKinds
	}
	views[0].alias = path.Base(views[0].file)
	views[1].alias = views[0].alias
	return views, leave, nil
}

// look sets whether at names a folder or a file.
func (v *view) look(ctx context.Context, at api.FilesAt) error {
	v.at = api.FilesAt{Space: at.Space, Root: at.Root}
	if at.Path == "" {
		return nil
	}
	dir, name := path.Split(at.Path)
	ask := v.at
	ask.Path = path.Clean(dir)
	if ask.Path == "." {
		ask.Path = ""
	}
	got, err := v.host.Check(ctx, api.TransferCheck{FilesAt: ask, Names: []string{name}})
	switch {
	case err != nil:
		return failed(fsys.OpLstat, at.Path, err)
	case len(got.Names) != 1:
		return errAnswer
	case got.Names[0].Kind == "":
		return fsys.ErrNotExist
	case got.Names[0].Kind == api.FileKindDir:
		v.base = at.Path
	default:
		v.file = at.Path
	}
	return nil
}

// PathOf is the path below the root of a side that the path of an entry means, "" while that is not known.
func (c *Comparison) PathOf(side int, name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	rel, err := c.views[side].rel("/" + name)
	if err != nil { // the right one of two files has another name
		return ""
	}
	return rel
}

// Content reads the file of an entry on one side, to show how the two differ. It connects anew and waits, so it must
// not be called where keys are handled.
func (c *Comparison) Content(ctx context.Context, side int, name string) ([]byte, error) {
	c.mu.Lock()
	v := c.views[side]
	c.mu.Unlock()
	if v.host == nil || !fs.ValidPath(name) {
		return nil, c.failure(side, fs.ErrInvalid)
	}
	h, err := connect(ctx, c.places[side])
	if err != nil {
		return nil, c.failure(side, err)
	}
	defer func() { _ = h.Close() }()
	v.host = h
	data, err := v.content(ctx, "/"+name)
	if err != nil {
		return nil, c.failure(side, err)
	}
	return data, nil
}

func (v *view) content(ctx context.Context, name string) ([]byte, error) {
	f, err := v.Open(ctx, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat(ctx)
	switch {
	case err != nil:
		return nil, err
	case info.Size > MaxContent:
		return nil, ErrTooLarge
	}
	data := make([]byte, info.Size)
	if _, err := f.ReadAt(ctx, data, 0); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return data, nil
}
