package remotefs

import (
	"errors"
	"io"
	"io/fs"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Open opens a regular file, which can io.Seeker, or a folder, which can only be asked about.
func (f *FS) Open(name string) (fs.File, error) {
	opened, err := f.openFile(name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return opened, nil
}

func (f *FS) openFile(name string) (fs.File, error) {
	real, dir, err := f.resolve(f.ctx, name)
	switch {
	case err != nil:
		return nil, err
	case dir:
		return &file{fs: f, name: name, info: folderInfo(name)}, nil
	}
	e, err := f.entry(f.ctx, real)
	if err != nil {
		return nil, err
	}
	i, err := fileInfo(name, e)
	if err != nil {
		return nil, err
	}
	// Reading nothing tells now that the file may not be read.
	if _, err := f.read(real, i.revision, 0, 0); err != nil {
		return nil, err
	}
	return &file{fs: f, name: name, real: real, info: i}, nil
}

// file is an open file or folder. It holds the last part that was read.
type file struct {
	fs         *FS
	name, real string
	info       info

	mu     sync.Mutex
	offset int64
	part   []byte
	at     int64 // of part
	closed bool
}

func (o *file) Stat() (fs.FileInfo, error) { return o.info, nil }

func (o *file) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.closed, o.part = true, nil
	return nil
}

// usable fails once the file or its file system is closed.
func (o *file) usable() error {
	if o.closed || o.fs.ctx.Err() != nil {
		return fs.ErrClosed
	}
	return nil
}

func (o *file) Read(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n, err := o.readAt(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = &fs.PathError{Op: "read", Path: o.name, Err: err}
	}
	o.offset += int64(n)
	return n, err
}

func (o *file) readAt(p []byte) (int, error) {
	switch err := o.usable(); {
	case err != nil:
		return 0, err
	case o.info.IsDir():
		return 0, fs.ErrInvalid
	case o.offset >= o.info.size:
		return 0, io.EOF
	case len(p) == 0:
		return 0, nil
	}
	if o.offset < o.at || o.offset >= o.at+int64(len(o.part)) {
		// shortcut: one part at a time, a round trip for each; read ahead if large files feel slow.
		size := int(min(api.MaxTransferPart, o.info.size-o.offset))
		part, err := o.fs.read(o.real, o.info.revision, o.offset, size)
		if err != nil {
			return 0, err
		}
		o.part, o.at = part, o.offset
	}
	return copy(p, o.part[o.offset-o.at:]), nil
}

// Seek sets where the next Read starts.
func (o *file) Seek(offset int64, whence int) (int64, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	err := o.usable()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += o.offset
	case io.SeekEnd:
		offset += o.info.size
	default:
		err = errors.Join(err, fs.ErrInvalid)
	}
	if err == nil && (offset < 0 || o.info.IsDir()) {
		err = fs.ErrInvalid
	}
	if err != nil {
		return 0, &fs.PathError{Op: "seek", Path: o.name, Err: err}
	}
	o.offset = offset
	return offset, nil
}
