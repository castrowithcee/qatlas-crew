package preview

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/remotefs"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// retryAfter is how long a machine is left alone after a failed connection. An open page asks once a second.
const retryAfter = 10 * time.Second

// folder is what a preview serves, with the file to show first.
type folder struct {
	path, name string
	files      *remotefs.FS
}

// find opens the git project around the file, or else and for o.Alone the folder of the file, and makes sure that the
// file can be read.
func find(ctx context.Context, o Order) (folder, error) {
	if strings.HasPrefix(o.File, ".") {
		return folder{}, ErrHidden
	}
	first, err := o.From.Open(ctx)
	switch {
	case errors.Is(err, transfer.ErrOutdated):
		return folder{}, err
	case err != nil:
		return folder{}, fmt.Errorf("%w (%w)", transfer.ErrLost, err)
	}
	l := &line{first: first, dial: o.From.Open}
	defer l.close()
	all := []folder{{path: o.Folder, name: o.File}}
	if !o.Alone {
		project, err := around(ctx, first, o)
		if err != nil {
			return folder{}, err
		}
		if project.path != "" && project.path != o.Folder {
			all = []folder{project, all[0]}
		}
	}
	for _, one := range all {
		one.files = remotefs.New(one.path, l.open)
		waits := context.AfterFunc(ctx, func() { _ = one.files.Close() })
		err = readable(one.files, one.name)
		if err == nil && waits() {
			return one, nil
		}
		waits()
		_ = one.files.Close()
		// A link on the way that leaves the project hides the file there, but not from its own folder.
		if !errors.Is(err, fs.ErrNotExist) {
			break
		}
	}
	return folder{}, errors.Join(err, ctx.Err())
}

func readable(files fs.FS, name string) error {
	f, err := files.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.IsDir() {
		return errors.Join(fs.ErrNotExist, err)
	}
	return nil
}

// around looks for .git in the folder of the file and in those above, one after the other, and returns the project the
// file is in, without a path if there is none. The server of a preview shows nothing below a hidden folder, so there
// a project further up does not count.
func around(ctx context.Context, side transfer.Side, o Order) (folder, error) {
	dir, name := o.Folder, o.File
	for {
		found, err := isProject(ctx, side, dir)
		if err != nil {
			return folder{}, err
		}
		if found {
			return folder{path: dir, name: name}, nil
		}
		above, part := split(dir)
		if part == "" || strings.HasPrefix(part, ".") {
			return folder{}, nil
		}
		dir, name = above, part+"/"+name
	}
}

// isProject reports that dir has a .git that git would take: one with a HEAD, or a file as in a worktree or a submodule.
// A folder that may not be read has none.
func isProject(ctx context.Context, side transfer.Side, dir string) (bool, error) {
	kind, err := kindOf(ctx, side, api.FilesAt{Root: dir}, ".git")
	if kind != api.FileKindDir && kind != api.FileKindLink {
		return kind == api.FileKindFile, err
	}
	kind, err = kindOf(ctx, side, api.FilesAt{Root: dir, Path: ".git"}, "HEAD")
	return kind != "", err
}

// kindOf asks about one name in a folder. The error is only about the connection.
func kindOf(ctx context.Context, side transfer.Side, in api.FilesAt, name string) (string, error) {
	got, err := side.Check(ctx, api.TransferCheck{FilesAt: in, Names: []string{name}})
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.Is(err, transfer.ErrLost), errors.Is(err, transfer.ErrOutdated):
		return "", err
	case err != nil || len(got.Names) != 1:
		return "", nil
	}
	return got.Names[0].Kind, nil
}

// split returns the folder above dir and the name of dir there, "" for the root of a file system. dir is absolute and
// may be of Windows.
func split(dir string) (above, name string) {
	separator := "/"
	if !strings.HasPrefix(dir, "/") {
		separator = `\`
	}
	dir = strings.TrimRight(dir, separator)
	i := strings.LastIndex(dir, separator)
	if i < 0 || strings.HasPrefix(dir, `\\`) && strings.Count(dir, `\`) <= 3 { // \\host\share
		return "", ""
	}
	above, name = dir[:i], dir[i+1:]
	if above == "" || strings.HasSuffix(above, ":") {
		above += separator
	}
	return above, name
}

// line gives out the connection the folder was found with, and makes new ones after it.
type line struct {
	mu     sync.Mutex
	first  transfer.Side // nil once it is given out
	dial   func(context.Context) (transfer.Side, error)
	err    error // of the last connection
	failed time.Time
}

func (l *line) open(ctx context.Context) (transfer.Side, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if side := l.first; side != nil {
		l.first = nil
		return side, nil
	}
	if l.err != nil && time.Since(l.failed) < retryAfter {
		return nil, l.err
	}
	side, err := l.dial(ctx)
	if l.err, l.failed = err, time.Now(); ctx.Err() != nil {
		l.err = nil // it says nothing about the machine
	}
	return side, err
}

func (l *line) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.first != nil {
		_ = l.first.Close()
		l.first = nil
	}
}
