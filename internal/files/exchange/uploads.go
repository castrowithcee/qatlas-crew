package exchange

import (
	"context"
	"errors"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

// MaxOpen bounds the files that are open for their parts.
const MaxOpen = 32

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
	u.mu.Unlock()
	for _, one := range open {
		one.discard()
	}
	return nil
}
