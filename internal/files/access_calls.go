package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
)

// The calls of fsys.FS that take a path. Each says how it works through the open folder and how outside of it.

// look makes a call that changes nothing.
func look[T any](ctx context.Context, a *Access, op fsys.Op, name string, in func(rel string) (T, error),
	out func(ctx context.Context, name string) (T, error),
) (T, error) {
	var none T
	rel, err := a.enter(ctx, op, name, false)
	if err != nil {
		return none, err
	}
	if rel == "" {
		return out(ctx, name)
	}
	got, err := in(rel)
	if err != nil {
		return none, a.failed(op, name, err, rel)
	}
	return got, nil
}

// change makes a call that changes something, in the trash if not in the folder.
func (a *Access) change(ctx context.Context, op fsys.Op, name string, in func(rel string) error, out func() error) error {
	rel, err := a.enter(ctx, op, name, true)
	if err != nil {
		return err
	}
	if rel == "" {
		return out()
	}
	return a.failed(op, name, in(rel), rel)
}

// List implements fsys.FS.
func (a *Access) List(ctx context.Context, name string) (fsys.Listing, error) {
	return look(ctx, a, fsys.OpList, name, func(rel string) (fsys.Listing, error) { return a.list(name, rel) }, a.files.List)
}

// Stat implements fsys.FS.
func (a *Access) Stat(ctx context.Context, name string) (fsys.Info, error) {
	return look(ctx, a, fsys.OpStat, name, func(rel string) (fsys.Info, error) {
		st, err := a.tree.root.Stat(rel)
		if err != nil {
			return fsys.Info{}, err
		}
		return infoOf(name, st), nil
	}, a.files.Stat)
}

// Lstat implements fsys.FS.
func (a *Access) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	return look(ctx, a, fsys.OpLstat, name, func(rel string) (fsys.Info, error) { return a.tree.lstat(name, rel) }, a.files.Lstat)
}

// ReadLink implements fsys.FS.
func (a *Access) ReadLink(ctx context.Context, name string) (string, error) {
	return look(ctx, a, fsys.OpReadLink, name, func(rel string) (string, error) { return a.tree.target(name, rel) }, a.files.ReadLink)
}

// Open implements fsys.FS.
func (a *Access) Open(ctx context.Context, name string) (fsys.File, error) {
	return look(ctx, a, fsys.OpOpen, name, func(rel string) (fsys.File, error) {
		if rel == "." {
			return nil, ErrKind
		}
		f, _, err := a.tree.open(rel, false)
		if err != nil {
			return nil, err
		}
		return &openFile{f: f, name: name}, nil
	}, a.files.Open)
}

// Space implements fsys.FS. It asks the system by the name of the entry, since nothing of it can come out.
func (a *Access) Space(ctx context.Context, name string) (fsys.Space, error) {
	return look(ctx, a, fsys.OpSpace, name, func(rel string) (fsys.Space, error) {
		at, err := a.named(rel)
		if err != nil {
			return fsys.Space{}, err
		}
		return a.files.Space(ctx, at)
	}, a.files.Space)
}

// Create implements fsys.FS.
func (a *Access) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	return a.change(ctx, fsys.OpCreate, name, func(rel string) error { return a.tree.fillNew(ctx, rel, perm, content) },
		func() error { return a.files.Create(ctx, name, perm, content) })
}

// Rename implements fsys.FS.
func (a *Access) Rename(ctx context.Context, from, to string) error {
	return a.rename(ctx, from, to, a.tree.rename, false)
}

// RenameOver implements fsys.FS.
func (a *Access) RenameOver(ctx context.Context, from, to string) error {
	return a.rename(ctx, from, to, a.tree.root.Rename, true)
}

func (a *Access) rename(ctx context.Context, from, to string, in func(from, to string) error, over bool) error {
	if err := fsys.CheckPath(fsys.OpRename, to); err != nil {
		return err
	}
	relFrom, err := a.enter(ctx, fsys.OpRename, from, true)
	if err != nil {
		return err
	}
	relTo, err := a.enter(ctx, fsys.OpRename, to, true)
	if err != nil {
		return err
	}
	if relFrom != "" && relTo != "" {
		return a.failed(fsys.OpRename, from, in(relFrom, relTo), relFrom, relTo)
	}
	// Into the trash or out of it.
	source, err := a.above(from, relFrom)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := a.above(to, relTo)
	if err != nil {
		return err
	}
	defer target.Close()
	if err := fault("kit move"); err != nil {
		return refusal(fsys.OpRename, from, err)
	}
	err = source.Move(path.Base(from), target, path.Base(to), local.MoveOptions{Replace: over})
	var known *fsys.Error
	if errors.As(err, &known) {
		known.Path = from // it has only the last part
	}
	return err
}

// above opens the folder that holds name: through the open folder for its entry rel, and for an empty rel in the
// trash, where the folder itself must not be a link.
func (a *Access) above(name, rel string) (*local.Folder, error) {
	if rel == "" {
		dir, err := openTrash(fsys.Native("", path.Dir(name)))
		return dir, refusal(fsys.OpRename, name, err)
	}
	// The trash notes the path an entry came from, which is wrong once the folder is another one.
	if _, err := a.named("."); err != nil {
		return nil, refusal(fsys.OpRename, name, err)
	}
	root, err := a.tree.root.OpenRoot(path.Dir(rel))
	if err != nil {
		return nil, a.failed(fsys.OpRename, name, err, path.Dir(rel))
	}
	defer root.Close()
	return local.FolderOf(root)
}

// openTrash opens the folder at without asking to read it, which macOS may refuse for the trash. A link in its place is
// ErrLink.
func openTrash(at string) (*local.Folder, error) {
	dir, err := local.OpenFolder(at)
	if err != nil {
		// A junction of Windows is irregular.
		if info, statErr := os.Lstat(at); statErr == nil && info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil, ErrLink
		}
	}
	return dir, err
}

// Remove implements fsys.FS.
func (a *Access) Remove(ctx context.Context, name string) error {
	return a.change(ctx, fsys.OpRemove, name, a.tree.root.Remove, func() error { return a.files.Remove(ctx, name) })
}

// Mkdir implements fsys.FS. Outside of the folder it is allowed where a look is, as the trash may need the folders
// above it.
func (a *Access) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	if err := fsys.CheckName(a.files, fsys.OpMkdir, name); err != nil {
		return err
	}
	_, err := look(ctx, a, fsys.OpMkdir, name,
		func(rel string) (struct{}, error) { return struct{}{}, a.tree.root.Mkdir(rel, perm.Perm()) },
		func(ctx context.Context, name string) (struct{}, error) {
			return struct{}{}, a.files.Mkdir(ctx, name, perm)
		})
	return err
}

// Chmod implements fsys.FS. Unlike what that says, neither it nor Chown follows a link.
func (a *Access) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	return a.change(ctx, fsys.OpChmod, name, func(rel string) error {
		return a.rights(name, rel, func() error { return a.tree.chmod(rel, mode) })
	}, func() error { return a.files.Chmod(ctx, name, mode) })
}

// Chown implements fsys.FS.
func (a *Access) Chown(ctx context.Context, name string, uid, gid int) error {
	return a.change(ctx, fsys.OpChown, name, func(rel string) error {
		return a.rights(name, rel, func() error { return a.tree.chown(rel, uid, gid) })
	}, func() error { return a.files.Chown(ctx, name, uid, gid) })
}

func (a *Access) rights(name, rel string, change func() error) error {
	if a.Can(fsys.CanRights) {
		return change()
	}
	if _, err := a.tree.root.Stat(rel); err != nil {
		return err
	}
	return fsys.NotOnWindows(fsys.OpChmod, name)
}

// SetModTime implements fsys.FS.
func (a *Access) SetModTime(ctx context.Context, name string, when time.Time) error {
	return a.change(ctx, fsys.OpSetModTime, name, func(rel string) error { return a.tree.root.Chtimes(rel, time.Time{}, when) },
		func() error { return a.files.SetModTime(ctx, name, when) })
}

// Symlink implements fsys.FS. Where the link leads does not matter, for nothing here follows it out of the folder.
func (a *Access) Symlink(ctx context.Context, target, name string) error {
	return a.change(ctx, fsys.OpSymlink, name, func(rel string) error {
		stored := filepath.FromSlash(target)
		if strings.HasPrefix(target, "/") {
			stored = fsys.Native("", target)
		}
		return a.tree.root.Symlink(stored, rel)
	}, func() error { return a.files.Symlink(ctx, target, name) })
}

// Replace implements fsys.FS and is refused, as Tree.Save saves files.
func (a *Access) Replace(ctx context.Context, name string, _ fsys.Content, _ fsys.Version) (fsys.Info, error) {
	if _, err := a.enter(ctx, fsys.OpReplace, name, true); err != nil {
		return fsys.Info{}, err
	}
	return fsys.Info{}, &fsys.Error{Op: fsys.OpReplace, Path: name, Kind: fsys.ErrUnsupported}
}
