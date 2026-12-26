package exchange

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

// MaxOpen bounds the files that are open for their parts.
const MaxOpen = 32

const (
	// stallAfter is how long open files wait without any request that writes, before they are given up: a line that
	// has gone silent is not noticed for many minutes. It is longer than a client takes to give up such a line.
	// shortcut: a part counts once it is there as a whole, so a line fails on which the largest one takes longer, which
	// is one of less than about 10 kbit/s.
	stallAfter = 5 * time.Minute
	// beat is how often open files are looked at, and marked as still in use for files.Tree.Sweep.
	beat = 15 * time.Second
)

var errEnded = errors.New("the transfer has ended")

// upload is a file of which only a part has arrived.
type upload struct {
	in   *files.Incoming
	tree *files.Tree // its own, for later requests
	// The content comes from here if there is a source.
	from   *files.Tree
	source *api.TransferSource
}

func (u *upload) close() {
	for _, tree := range []*files.Tree{u.tree, u.from} {
		if tree != nil {
			_ = tree.Close()
		}
	}
}

func (u *upload) discard() {
	u.in.Discard()
	u.close()
}

// carry copies a part from the source.
func (u *upload) carry(ctx context.Context, offset, size int64) error {
	if u.source == nil {
		return files.ErrUnfit
	}
	for size > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(size, api.MaxTransferPart)
		data, err := u.from.ReadPart(u.source.Path, u.source.Revision, offset, int(n))
		if err != nil {
			return err
		}
		if allZero(data) {
			err = u.in.Zeros(n, offset)
		} else {
			err = u.in.Write(data, offset)
		}
		if err != nil {
			return err
		}
		offset, size = offset+n, size-n
	}
	return nil
}

// uploads are the open files of a Files. They go with it.
type uploads struct {
	mu   sync.Mutex
	over bool
	last uint64
	open map[uint64]*upload

	// Any part shows that the line is alive, so the files of a connection wait together: one of many may well get
	// no part for a long time on a slow line.
	now   func() time.Time // nil for time.Now
	busy  int              // requests that are writing
	used  time.Time        // when the last one ended
	timer *time.Timer      // nil while nothing is watched
	swept map[string]bool  // folders that have been cleared of leftovers
}

func (u *uploads) time() time.Time {
	if u.now != nil {
		return u.now()
	}
	return time.Now()
}

// active notes a request that writes. It returns what notes its end.
func (u *uploads) active() (done func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.busy++
	return func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.busy--
		u.used = u.time()
		if u.timer == nil && len(u.open) > 0 {
			u.timer = time.AfterFunc(beat, u.watch)
		}
	}
}

// watch gives up the open files of a silent line, and marks the others as in use. A file that is given up stays
// known until its end, so that a part that still comes gets told why.
func (u *uploads) watch() {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch {
	case u.over || len(u.open) == 0:
		u.timer = nil
		return
	case u.busy == 0 && u.time().Sub(u.used) >= stallAfter:
		for _, one := range u.open {
			one.in.Abandon(files.ErrStalled)
		}
		u.timer = nil
		return
	}
	for _, one := range u.open {
		one.in.Touch(u.time())
	}
	u.timer = time.AfterFunc(beat, u.watch)
}

// sweep removes what an earlier crash has left in the folder dir, once for each.
func (u *uploads) sweep(folder *files.Tree, at api.FilesAt, dir string) {
	key := string(at.Space) + "\x00" + at.Root + "\x00" + at.Path + "\x00" + dir
	u.mu.Lock()
	done := u.swept[key]
	if u.swept == nil {
		u.swept = map[string]bool{}
	}
	u.swept[key] = true
	u.mu.Unlock()
	if !done {
		folder.Sweep(dir, u.time())
	}
}

func (u *uploads) add(one *upload) (id uint64, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch {
	case u.over:
		return 0, errEnded
	case len(u.open) >= MaxOpen:
		return 0, invalid("too many files are open")
	case u.open == nil:
		u.open = map[uint64]*upload{}
	}
	u.last++
	u.open[u.last] = one
	return u.last, nil
}

// find returns an open file, with take for the last time.
func (u *uploads) find(id uint64, take bool) (*upload, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	one := u.open[id]
	if one == nil {
		return nil, invalid("no such file is open")
	}
	if take {
		delete(u.open, id)
	}
	return one, nil
}

// Close gives up what is not finished.
func (u *uploads) Close() error {
	u.mu.Lock()
	open := u.open
	u.over, u.open = true, nil
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	u.mu.Unlock()
	for _, one := range open {
		one.discard()
	}
	return nil
}
