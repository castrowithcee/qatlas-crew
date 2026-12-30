package compare

import (
	"context"
	"io"
	"io/fs"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// The rest of fsys.FS: a view changes nothing, runs nothing and knows nothing of Windows rights.

// Can reports that a view offers nothing beyond reading.
func (v *view) Can(fsys.Capability) bool { return false }

func unsupported(op fsys.Op, name string) error {
	return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrUnsupported}
}

func (v *view) Home(context.Context) (string, error) { return "", unsupported(fsys.OpHome, "") }

func (v *view) Space(_ context.Context, name string) (fsys.Space, error) {
	return fsys.Space{}, unsupported(fsys.OpSpace, name)
}

func (v *view) Security(_ context.Context, name string) (fsys.Security, error) {
	return fsys.Security{}, unsupported(fsys.OpSecurity, name)
}

func (v *view) Identity(context.Context) (fsys.Identity, error) {
	return fsys.Identity{}, unsupported(fsys.OpIdentity, "")
}

func (v *view) Accounts(context.Context, []string) ([]fsys.Account, error) {
	return nil, unsupported(fsys.OpAccounts, "")
}

func (v *view) Create(_ context.Context, name string, _ fs.FileMode, _ io.Reader) error {
	return unsupported(fsys.OpCreate, name)
}

func (v *view) Replace(_ context.Context, name string, _ fsys.Content, _ fsys.Version) (fsys.Info, error) {
	return fsys.Info{}, unsupported(fsys.OpReplace, name)
}

func (v *view) Rename(_ context.Context, from, _ string) error {
	return unsupported(fsys.OpRename, from)
}

func (v *view) RenameOver(_ context.Context, from, _ string) error {
	return unsupported(fsys.OpRename, from)
}

func (v *view) Remove(_ context.Context, name string) error { return unsupported(fsys.OpRemove, name) }

func (v *view) Mkdir(_ context.Context, name string, _ fs.FileMode) error {
	return unsupported(fsys.OpMkdir, name)
}

func (v *view) Symlink(_ context.Context, _, name string) error {
	return unsupported(fsys.OpSymlink, name)
}

func (v *view) Chmod(_ context.Context, name string, _ fs.FileMode) error {
	return unsupported(fsys.OpChmod, name)
}

func (v *view) Chown(_ context.Context, name string, _, _ int) error {
	return unsupported(fsys.OpChown, name)
}

func (v *view) SetModTime(_ context.Context, name string, _ time.Time) error {
	return unsupported(fsys.OpSetModTime, name)
}

func (v *view) SetSecurity(_ context.Context, name string, _, _ fsys.Security) error {
	return unsupported(fsys.OpSetSecurity, name)
}

func (v *view) Run(context.Context, fsys.Command) (int, error) {
	return 0, unsupported(fsys.OpRun, "")
}
