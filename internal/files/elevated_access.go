package files

import (
	"context"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// ElevatedAccess is Access through a service with more rights: the way for the operations of the kit into one folder
// and to nothing outside of it. It refuses every link, on the way and at the end.
//
// The service only takes paths. A link that another program puts in the way between the look at a path and the call
// therefore leads that one call out of the folder, as in Elevated.Save.
type ElevatedAccess struct {
	fsys.NoSecurity
	files fsys.FS
	tree  elevatedTree
}

var _ fsys.FS = (*ElevatedAccess)(nil)

// Access returns the way of the kit into the folder root.
func (e *Elevated) Access(root string) *ElevatedAccess {
	return &ElevatedAccess{files: e.files, tree: elevatedTree{e.client, path.Clean(root)}}
}

// Path is Access.Path.
func (a *ElevatedAccess) Path(rel string) (string, error) {
	name, err := unlinked(a.tree, rel)
	if err != nil {
		return "", serviceError(err)
	}
	return a.tree.at(name), nil
}

// check looks at the folders on the way to name, and with whole at name too, right before a call.
func (a *ElevatedAccess) check(ctx context.Context, op fsys.Op, name string, whole bool) error {
	if err := fsys.CheckPath(op, name); err != nil {
		return err
	}
	if name == a.tree.root || !under(name, a.tree.root) {
		return refusal(op, name, ErrOutside)
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(name, a.tree.root), "/")
	if _, err := Check(rel); err != nil {
		return refusal(op, name, err)
	}
	if err := fault("kit call"); err != nil {
		return refusal(op, name, err)
	}
	at, parts := a.tree.root, strings.Split(rel, "/")
	if !whole {
		parts = parts[:len(parts)-1]
	}
	for _, part := range parts {
		at = path.Join(at, part)
		info, err := a.files.Lstat(ctx, at)
		if err != nil {
			return err
		}
		if info.Mode&fs.ModeSymlink != 0 {
			return refusal(op, name, ErrLink)
		}
	}
	return nil
}

// Can implements fsys.FS.
func (a *ElevatedAccess) Can(c fsys.Capability) bool { return c == fsys.CanRights }

// List implements fsys.FS.
func (a *ElevatedAccess) List(ctx context.Context, name string) (fsys.Listing, error) {
	if err := a.check(ctx, fsys.OpList, name, true); err != nil {
		return nil, err
	}
	return a.files.List(ctx, name)
}

// Lstat implements fsys.FS.
func (a *ElevatedAccess) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	if err := a.check(ctx, fsys.OpLstat, name, false); err != nil {
		return fsys.Info{}, err
	}
	return a.files.Lstat(ctx, name)
}

// Chmod implements fsys.FS.
func (a *ElevatedAccess) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	if err := a.check(ctx, fsys.OpChmod, name, true); err != nil {
		return err
	}
	return a.files.Chmod(ctx, name, mode)
}

// Chown implements fsys.FS.
func (a *ElevatedAccess) Chown(ctx context.Context, name string, uid, gid int) error {
	if err := a.check(ctx, fsys.OpChown, name, true); err != nil {
		return err
	}
	return a.files.Chown(ctx, name, uid, gid)
}

// The other calls of fsys.FS are refused, as nothing needs them with more rights.

func refused(op fsys.Op, name string) error {
	return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrUnsupported}
}

// Home implements fsys.FS.
func (a *ElevatedAccess) Home(context.Context) (string, error) { return "", refused(fsys.OpHome, "") }

// Stat implements fsys.FS.
func (a *ElevatedAccess) Stat(_ context.Context, name string) (fsys.Info, error) {
	return fsys.Info{}, refused(fsys.OpStat, name)
}

// ReadLink implements fsys.FS.
func (a *ElevatedAccess) ReadLink(_ context.Context, name string) (string, error) {
	return "", refused(fsys.OpReadLink, name)
}

// Open implements fsys.FS.
func (a *ElevatedAccess) Open(_ context.Context, name string) (fsys.File, error) {
	return nil, refused(fsys.OpOpen, name)
}

// Space implements fsys.FS.
func (a *ElevatedAccess) Space(_ context.Context, name string) (fsys.Space, error) {
	return fsys.Space{}, refused(fsys.OpSpace, name)
}

// Create implements fsys.FS.
func (a *ElevatedAccess) Create(_ context.Context, name string, _ fs.FileMode, _ io.Reader) error {
	return refused(fsys.OpCreate, name)
}

// Replace implements fsys.FS.
func (a *ElevatedAccess) Replace(_ context.Context, name string, _ fsys.Content, _ fsys.Version) (fsys.Info, error) {
	return fsys.Info{}, refused(fsys.OpReplace, name)
}

// Rename implements fsys.FS.
func (a *ElevatedAccess) Rename(_ context.Context, from, _ string) error {
	return refused(fsys.OpRename, from)
}

// RenameOver implements fsys.FS.
func (a *ElevatedAccess) RenameOver(_ context.Context, from, _ string) error {
	return refused(fsys.OpRename, from)
}

// Remove implements fsys.FS.
func (a *ElevatedAccess) Remove(_ context.Context, name string) error {
	return refused(fsys.OpRemove, name)
}

// Mkdir implements fsys.FS.
func (a *ElevatedAccess) Mkdir(_ context.Context, name string, _ fs.FileMode) error {
	return refused(fsys.OpMkdir, name)
}

// Symlink implements fsys.FS.
func (a *ElevatedAccess) Symlink(_ context.Context, _, name string) error {
	return refused(fsys.OpSymlink, name)
}

// SetModTime implements fsys.FS.
func (a *ElevatedAccess) SetModTime(_ context.Context, name string, _ time.Time) error {
	return refused(fsys.OpSetModTime, name)
}

// Run implements fsys.FS.
func (a *ElevatedAccess) Run(context.Context, fsys.Command) (int, error) {
	return 0, refused(fsys.OpRun, "")
}
