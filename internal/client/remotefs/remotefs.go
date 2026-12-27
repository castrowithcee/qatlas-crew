// Package remotefs shows one folder of a machine as a read-only fs.FS, by the methods that copy files. It has a
// connection of its own, so keys and screens do not wait for the files, and it never uses the rights of root.
//
// Nothing leaves the folder: the server refuses every path that would, and links are resolved here one name at a
// time and only below the folder. A link with an absolute target counts as missing, also one that points into the
// folder. Folders can be asked about but not listed, because the server would walk the whole tree below them.
package remotefs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// Besides these, errors match fs.ErrNotExist, fs.ErrPermission and fs.ErrClosed.
var (
	// ErrLost means that the machine cannot be reached.
	ErrLost = transfer.ErrLost
	// ErrOutdated means that the server there is too old.
	ErrOutdated = transfer.ErrOutdated
	// ErrChanged means that a file is no longer the one that was opened.
	ErrChanged = errors.New("the file changed while it was read")

	errAnswer = errors.New("the server there gave an answer that makes no sense")
)

// Open connects to the machine, as transfer.Place.Open does. It must not ask for anything.
type Open func(context.Context) (transfer.Side, error)

// FS is a folder of a machine. Its methods may be called from several goroutines.
type FS struct {
	root   string
	open   Open
	ctx    context.Context // ends with Close
	cancel context.CancelFunc

	mu   sync.Mutex
	side transfer.Side // nil while there is no connection
}

var _ fs.StatFS = (*FS)(nil)

// New shows the folder root, an absolute path as its machine writes it. It connects at the first access.
func New(root string, open Open) *FS {
	ctx, cancel := context.WithCancel(context.Background())
	return &FS{root: root, open: open, ctx: ctx, cancel: cancel}
}

// Close ends the connection. Every access after it fails with fs.ErrClosed.
func (f *FS) Close() error {
	f.cancel() // also ends a connection attempt that holds the lock
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.side == nil {
		return nil
	}
	err := f.side.Close()
	f.side = nil
	return err
}

func (f *FS) connect() (transfer.Side, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ctx.Err() != nil {
		return nil, fs.ErrClosed
	}
	if f.side != nil {
		return f.side, nil
	}
	side, err := f.open(f.ctx)
	switch {
	case errors.Is(err, ErrOutdated):
		return nil, err
	case err != nil:
		return nil, fmt.Errorf("%w (%w)", ErrLost, err)
	}
	f.side = side
	return side, nil
}

func (f *FS) drop(side transfer.Side) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.side == side {
		_ = side.Close()
		f.side = nil
	}
}

// ask makes a request, and makes it once more on a new connection if the old one has broken off. Every request
// here only reads, so it may be repeated.
func ask[R any](f *FS, ctx context.Context, do func(context.Context, transfer.Side) (R, error)) (out R, err error) {
	for again := false; ; again = true {
		side, err := f.connect()
		if err != nil {
			return out, err
		}
		out, err = do(ctx, side)
		if f.ctx.Err() != nil {
			return out, fs.ErrClosed
		}
		if !errors.Is(err, ErrLost) {
			return out, err
		}
		f.drop(side)
		if again {
			return out, err
		}
	}
}

// info describes a file or folder. A folder has no size and no time.
type info struct {
	name     string
	size     int64
	mode     fs.FileMode
	modified time.Time
	revision string // of a file
}

func (i info) Name() string       { return path.Base(i.name) }
func (i info) Size() int64        { return i.size }
func (i info) Mode() fs.FileMode  { return i.mode }
func (i info) ModTime() time.Time { return i.modified }
func (i info) IsDir() bool        { return i.mode.IsDir() }
func (i info) Sys() any           { return nil }

func folderInfo(name string) info { return info{name: name, mode: fs.ModeDir | 0o555} }

// fileInfo is that of an entry that files.transfer.list has found.
func fileInfo(name string, e api.TransferEntry) (info, error) {
	switch {
	case e.Reason != "":
		return info{}, refused(e.Reason)
	case e.Kind != api.FileKindFile:
		return info{}, ErrChanged
	case e.Size < 0 || e.Revision == "" || len(e.Revision) > maxRevision:
		return info{}, errAnswer
	}
	return info{name: name, size: e.Size, mode: 0o444, modified: time.Unix(0, e.Modified), revision: e.Revision}, nil
}

// Stat describes a file or folder, following links within the folder.
func (f *FS) Stat(name string) (fs.FileInfo, error) {
	i, err := f.stat(f.ctx, name)
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	return i, nil
}

func (f *FS) stat(ctx context.Context, name string) (info, error) {
	real, dir, err := f.resolve(ctx, name)
	switch {
	case err != nil:
		return info{}, err
	case dir:
		return folderInfo(name), nil
	}
	e, err := f.entry(ctx, real)
	if err != nil {
		return info{}, err
	}
	return fileInfo(name, e)
}
