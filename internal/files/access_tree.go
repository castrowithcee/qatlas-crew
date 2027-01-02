package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"runtime"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/fileretry"
	"github.com/castrowithcee/qatlas-kit/fsys"
)

// What Access does with the entry rel, all of it through the open folder. name is the path of the entry for the kit.

// infoOf describes the entry name for the kit.
func infoOf(name string, st fs.FileInfo) fsys.Info {
	info := fsys.Info{Name: path.Base(name), Size: st.Size(), Mode: st.Mode(), ModTime: st.ModTime(), UID: -1, GID: -1}
	describe(&info, st)
	return info
}

func (t *Tree) lstat(name, rel string) (fsys.Info, error) {
	st, err := t.root.Lstat(rel)
	if err != nil {
		return fsys.Info{}, err
	}
	info := infoOf(name, st)
	if st.Mode()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
		return info, nil
	}
	target, err := t.target(name, rel)
	if err == nil { // also a junction of Windows
		info.Mode, info.Link = info.Mode&^fs.ModeType|fs.ModeSymlink, target
	} else if st.Mode()&fs.ModeSymlink == 0 {
		err = nil
	}
	return info, err
}

// target is where a link leads, as the kit writes paths.
func (t *Tree) target(name, rel string) (string, error) {
	target, err := t.root.Readlink(rel)
	if err != nil {
		return "", err
	}
	if full := fsys.ParsePath(target); strings.HasPrefix(full, "/") {
		return full, nil
	}
	target = slashed(target)
	if strings.HasPrefix(target, "/") { // on Windows it begins at the drive of the link
		volume, _, _ := fsys.Volume(name)
		target = "/" + volume + target
	}
	return target, nil
}

// callerError is an error of the content, which goes back as it is.
type callerError struct{ error }

// steady reads the content of a new file until the context ends.
type steady struct {
	ctx     context.Context
	content io.Reader
}

func (s steady) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := s.content.Read(p)
	if err != nil && err != io.EOF {
		err = callerError{err}
	}
	return n, err
}

// fillNew makes a file, which appears only once it is complete and replaces nothing.
func (t *Tree) fillNew(ctx context.Context, rel string, perm fs.FileMode, content io.Reader) error {
	if _, err := t.root.Lstat(rel); err == nil {
		return fs.ErrExist
	}
	name, err := tempPrefix.Name(runtime.GOOS == "windows")
	if err != nil {
		return err
	}
	tmp := path.Join(path.Dir(rel), name)
	f, err := t.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm.Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(f, steady{ctx, content})
	err = errors.Join(err, f.Close())
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = fault("kit publish")
	}
	if err == nil {
		err = fileretry.Do(func() error { return t.publish(tmp, rel, perm.Perm()) }, retry)
	}
	if err != nil {
		_ = fileretry.Do(func() error { return t.root.Remove(tmp) }, retry)
	}
	return err
}

// publish gives a new file its name. Where the system has no hard links, an empty file takes the name first, since a
// rename would replace what another program puts there.
func (t *Tree) publish(tmp, rel string, perm fs.FileMode) error {
	err := t.root.Link(tmp, rel)
	if err == nil {
		if err = t.root.Remove(tmp); err != nil {
			_ = t.root.Remove(rel)
		}
		return err
	}
	if errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := t.root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm|0o200)
	if err != nil {
		return err
	}
	if err = errors.Join(f.Close(), t.root.Rename(tmp, rel)); err != nil {
		_ = t.root.Remove(rel)
	}
	return err
}

// partSize is how many entries of a folder are read at once.
const partSize = 512

// listing reads a folder for the kit.
type listing struct {
	a         *Access
	name, rel string
	dir       *os.File
}

func (a *Access) list(name, rel string) (fsys.Listing, error) {
	at := rel
	if at == "." {
		at = ""
	}
	dir, _, err := a.tree.open(at, true)
	if errors.Is(err, ErrKind) {
		err = syscall.ENOTDIR
	}
	if err != nil {
		return nil, err
	}
	return &listing{a: a, name: name, rel: rel, dir: dir}, nil
}

// Next implements fsys.Listing.
func (l *listing) Next(ctx context.Context) ([]fsys.Info, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, refusal(fsys.OpList, l.name, err)
		}
		entries, err := l.dir.ReadDir(partSize)
		part := make([]fsys.Info, 0, len(entries))
		for _, e := range entries {
			name := path.Join(l.name, e.Name())
			if fsys.WithNameOnly(ctx, name) {
				part = append(part, fsys.Info{Name: e.Name(), Mode: e.Type(), NameOnly: true})
				continue
			}
			info, err := l.a.tree.lstat(name, path.Join(l.rel, e.Name()))
			switch {
			case err == nil:
				part = append(part, info)
			case !errors.Is(err, fs.ErrNotExist):
				part = append(part, fsys.Info{Name: e.Name(), Mode: e.Type(), NameOnly: true})
			}
		}
		if len(part) > 0 {
			return part, nil
		}
		if err == io.EOF {
			return nil, io.EOF
		}
		if err != nil {
			return nil, refusal(fsys.OpList, l.name, err)
		}
	}
}

// Close implements fsys.Listing.
func (l *listing) Close() error { return refusal(fsys.OpList, l.name, l.dir.Close()) }

// openFile is a file open for the kit.
type openFile struct {
	f    *os.File
	name string
}

// ReadAt implements fsys.File.
func (f *openFile) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	n, err := io.ReadFull(steady{ctx, io.NewSectionReader(f.f, off, int64(len(p)))}, p)
	var own callerError
	switch {
	case errors.As(err, &own):
		err = own.error
	case err == io.ErrUnexpectedEOF:
		err = io.EOF
	}
	if err == io.EOF {
		return n, err
	}
	return n, refusal(fsys.OpRead, f.name, err)
}

// Stat implements fsys.File.
func (f *openFile) Stat(ctx context.Context) (fsys.Info, error) {
	st, err := f.f.Stat()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return fsys.Info{}, refusal(fsys.OpStat, f.name, err)
	}
	return infoOf(f.name, st), nil
}

// Close implements fsys.File.
func (f *openFile) Close() error { return refusal(fsys.OpRead, f.name, f.f.Close()) }
