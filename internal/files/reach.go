package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// reach is a way of the kit into one folder and what the operations of this package need of it besides: Access, and
// ElevatedAccess for what takes more rights.
type reach interface {
	fsys.FS
	// top is the folder for the kit.
	top() string
	// rel is the path of name, an entry for the kit, below the folder, "" for the folder itself.
	rel(name string) string
	Path(rel string) (string, error)
	// folder is the path for the kit of the folder rel. A link that stays inside may lead there.
	folder(rel string) (string, error)
	// mark describes what is at name now, also in the trash.
	mark(ctx context.Context, name string) (mark, error)
	// hand gives the copy at, which moves to another file system, what the entry from has besides its content, and
	// writes it to the disk. settle does the latter for the folder dir and those above it, each once.
	hand(ctx context.Context, from, at string) error
	settle(ctx context.Context, dir string, done map[string]error) error
}

var _ reach = (*Access)(nil)

func relTo(top, name string) string {
	return strings.TrimPrefix(strings.TrimPrefix(name, strings.TrimSuffix(top, "/")), "/")
}

// elevated reports whether way uses more rights than this process has.
func elevated(way reach) bool {
	more, ok := way.(fsys.Rooted)
	return ok && more.Root()
}

// mark tells an entry from another one that has its name later.
type mark struct {
	info fsys.Info
	file fs.FileInfo // nil if this process cannot see it
}

func (m mark) same(o mark) bool {
	if m.file != nil && o.file != nil {
		return os.SameFile(m.file, o.file)
	}
	// The service does not number the entries. The kit compares size and time of a file besides.
	return m.info.Mode.Type() == o.info.Mode.Type() && m.info.UID == o.info.UID && m.info.GID == o.info.GID
}

func missing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, fsys.ErrNotExist)
}

// Denied reports whether err says that this process may not do it, but root might.
func Denied(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, fsys.ErrPermission) || errors.Is(err, ErrDenied) ||
		errors.Is(err, ErrRights)
}

func (a *Access) top() string { return a.root }

func (a *Access) folder(rel string) (string, error) {
	name, err := a.tree.resolve(rel)
	if err != nil {
		return "", err
	}
	info, err := a.tree.root.Stat(path.Join(".", name))
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", ErrKind
	}
	return path.Join(a.root, name), nil
}

func (a *Access) mark(_ context.Context, name string) (mark, error) {
	var st fs.FileInfo
	var err error
	if under(name, a.root) && !a.inTrash(name, true) {
		st, err = a.tree.root.Lstat(a.rel(name))
	} else {
		st, err = os.Lstat(fsys.Native("", name))
	}
	if err != nil {
		return mark{}, err
	}
	return mark{info: infoOf(name, st), file: st}, nil
}

func (a *Access) hand(_ context.Context, from, at string) error {
	info, err := a.tree.root.Lstat(a.rel(from))
	if err != nil || !info.IsDir() && !info.Mode().IsRegular() {
		return err
	}
	return a.tree.handRights(a.tree, a.rel(from), a.rel(at), info)
}

func (a *Access) settle(_ context.Context, dir string, done map[string]error) error {
	return a.tree.keep(path.Join(".", a.rel(dir)), done)
}

func (a *ElevatedAccess) mark(ctx context.Context, name string) (mark, error) {
	info, err := a.Lstat(ctx, name)
	if err != nil {
		return mark{}, serviceError(err)
	}
	m := mark{info: info}
	if st, err := os.Lstat(fsys.Native("", name)); err == nil {
		m.file = st
	}
	return m, nil
}

func (a *ElevatedAccess) hand(ctx context.Context, from, at string) error {
	info, err := a.Lstat(ctx, from)
	if err != nil || !info.Mode.IsDir() && !info.Mode.IsRegular() {
		return err
	}
	// The kit has given it owner and permissions. The service cannot give it an access list, and nobody knows whom that
	// of the original has kept out.
	if plainRights(from) != nil {
		if err := a.Chmod(ctx, at, info.Mode&0o700); err != nil {
			return err
		}
	}
	if err := a.sync(ctx, at); err != nil && !info.Mode.IsDir() {
		return errUnwritten
	}
	return nil
}

// sync writes the entry at name to the disk, as far as the service can.
func (a *ElevatedAccess) sync(ctx context.Context, name string) error {
	return a.do(ctx, fsys.OpOpen, true, func() error {
		f, err := a.tree.client.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		return syncFile(f)
	}, name)
}

func (a *ElevatedAccess) settle(ctx context.Context, dir string, done map[string]error) error {
	for ; a.inside(dir); dir = path.Dir(dir) {
		if _, known := done[dir]; !known {
			// shortcut: not every service writes a folder to the disk by itself, and it does not say why.
			done[dir] = nil
			_ = a.sync(ctx, dir)
		}
	}
	return ctx.Err()
}
