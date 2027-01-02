package files

import (
	"context"
	"io"
	"io/fs"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/client/remotefs"
)

// A file that does not show as text is read here, on a connection of its own, so that neither keys nor screens wait
// for it. It is never read with the rights of root.

// progressEvery is how often the progress of such a file is drawn.
const progressEvery = 200 * time.Millisecond

// ownFetch is a file on its way over its own connection.
type ownFetch struct {
	stop        context.CancelFunc
	done, total atomic.Int64
	known       atomic.Bool // what is read is what the caller wants to show
}

// percent is how much has come.
func (o *ownFetch) percent() int {
	total := o.total.Load()
	if total <= 0 {
		return 0
	}
	return int(min(o.done.Load()*100/total, 100))
}

type mediaTick struct{ of *ownFetch }

// counted tells how much of a file has been read.
type counted struct {
	r io.Reader
	o *ownFetch
}

func (c counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.o.done.Add(int64(n))
	return n, err
}

// fetchOwn opens the file on its own connection and gives it to work, which runs outside of the event loop. done runs
// in it afterwards, not if the file is closed or the fetch stopped meanwhile.
func (f *File) fetchOwn(open remotefs.Open, work func(ctx context.Context, o *ownFetch, r io.Reader, size int64) error,
	done func(o *ownFetch, err error),
) *ownFetch {
	ctx, stop := context.WithCancel(f.life)
	o := &ownFetch{stop: stop}
	root, path := f.root, f.path
	f.client.Do(func() error {
		files := remotefs.New(root, open)
		defer func() { _ = files.Close() }()
		defer context.AfterFunc(ctx, func() { _ = files.Close() })()
		file, err := files.Open(path)
		if err != nil {
			return err
		}
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fs.ErrInvalid
		}
		o.total.Store(info.Size())
		return work(ctx, o, counted{file, o}, info.Size())
	}, func(err error) {
		canceled := ctx.Err() != nil
		stop()
		if !canceled {
			done(o, err)
		}
	})
	f.tickMedia(o)
	return o
}

func (f *File) tickMedia(o *ownFetch) {
	if cmd := f.after(progressEvery, func(time.Time) tea.Msg { return mediaTick{o} }); cmd != nil {
		f.cmds = append(f.cmds, cmd)
	}
}

// mediaTicks draws the progress again while the fetch goes on.
func (f *File) mediaTicks(msg mediaTick) {
	if f.media != nil && f.media.fetch == msg.of {
		f.tickMedia(msg.of)
	}
}
