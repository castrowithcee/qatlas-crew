package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// ElevatedAccess is Access through a service with more rights: the way for the operations of the kit into one folder
// and to nothing outside of it but the trash of root. It refuses every link, on the way and at the end.
//
// The service only takes paths. Whoever may write in a folder on the way can put a link there between the look at the
// path, which comes right before every call, and that call, and so lead this one call elsewhere. So a change goes only
// through such a folder once it was confirmed.
type ElevatedAccess struct {
	fsys.NoSecurity
	files fsys.FS
	// tree is the folder without a link on the way from the top. Its root is empty for an access to the trash alone.
	tree elevatedTree
	// bin is the trash in the home folder of root, empty for an access without a trash.
	bin string
	// turn lets one call after the other happen with its look, as the service does them. Another one in between would
	// only give a link more time to come.
	turn *sync.Mutex
	// shared refuses a change in a folder where others may write and that nobody has confirmed.
	shared *sharing
}

var (
	_ fsys.Rooted = (*ElevatedAccess)(nil)
	_ reach       = (*ElevatedAccess)(nil)
)

// Access returns the way of the kit into the folder root, and with trash also to the trash of root.
func (e *Elevated) Access(ctx context.Context, root string, trash bool) (*ElevatedAccess, error) {
	real, err := fsys.RealPath(ctx, e.files, path.Clean(root))
	if err != nil {
		return nil, serviceError(err)
	}
	a := &ElevatedAccess{files: e.files, tree: elevatedTree{e.client, real}, turn: &e.turn, shared: e.shared}
	info, err := e.files.Lstat(ctx, real)
	if err != nil {
		return nil, serviceError(err)
	}
	if !info.Mode.IsDir() {
		return nil, ErrKind
	}
	if trash {
		a.bin, err = e.rootTrash(ctx)
	}
	return a, serviceError(err)
}

func (a *ElevatedAccess) top() string { return a.tree.root }

func (a *ElevatedAccess) rel(name string) string { return relTo(a.tree.root, name) }

// Path is Access.Path.
func (a *ElevatedAccess) Path(rel string) (string, error) {
	name, err := unlinked(a.tree, rel)
	if err != nil {
		return "", serviceError(err)
	}
	return a.tree.at(name), nil
}

func (a *ElevatedAccess) folder(rel string) (string, error) {
	name, err := resolve(a.tree, rel)
	if err != nil {
		return "", serviceError(err)
	}
	info, err := a.tree.Lstat(name)
	if err != nil {
		return "", serviceError(err)
	}
	if !info.IsDir() {
		return "", ErrKind
	}
	return a.tree.at(name), nil
}

// inside reports whether name is an entry of the folder, not the folder itself.
func (a *ElevatedAccess) inside(name string) bool {
	return a.tree.root != "" && name != a.tree.root && under(name, a.tree.root)
}

// enter looks at every folder on the way to each of names from the top, and with whole at the names too, right before a
// call.
func (a *ElevatedAccess) enter(ctx context.Context, op fsys.Op, whole bool, names ...string) error {
	for _, name := range names {
		if err := fsys.CheckPath(op, name); err != nil {
			return err
		}
		if path.Clean(name) != name || a.binOf(name) == "" && !a.inside(name) {
			return refusal(op, name, ErrOutside)
		}
	}
	return a.walk(ctx, op, whole, names...)
}

// do makes a call right after enter.
func (a *ElevatedAccess) do(ctx context.Context, op fsys.Op, whole bool, call func() error, names ...string) error {
	a.turn.Lock()
	defer a.turn.Unlock()
	if err := a.enter(ctx, op, whole, names...); err != nil {
		return err
	}
	return call()
}

// seen is what is at a folder on the way.
type seen struct {
	info fsys.Info
	err  error
}

// walk is enter for names that are allowed. It asks for all folders at once, so that none of the answers is older than
// one round trip when the call follows.
func (a *ElevatedAccess) walk(ctx context.Context, op fsys.Op, whole bool, names ...string) error {
	if err := fault("kit call"); err != nil {
		return refusal(op, names[0], err)
	}
	found := map[string]*seen{}
	for _, name := range names {
		for at := name; at != "/"; at = path.Dir(at) {
			if whole || at != name {
				found[at] = &seen{}
			}
		}
	}
	var asked sync.WaitGroup
	for at, one := range found {
		asked.Go(func() { one.info, one.err = a.files.Lstat(ctx, at) })
	}
	asked.Wait()
	for _, name := range names {
		var way []string
		for at := name; at != "/"; at = path.Dir(at) {
			way = append(way, at)
		}
		for _, at := range slices.Backward(way) {
			if one := found[at]; one != nil {
				if err := a.passes(name, at, one); err != nil {
					return refusal(op, name, err)
				}
			}
		}
	}
	if !changes(op) {
		return nil
	}
	return refusal(op, names[0], a.shared.among(ctx, names, found))
}

// passes reports why the way to name cannot go through at. A trash has to be out of reach for everybody but root, who
// may have put a link above it.
func (a *ElevatedAccess) passes(name, at string, one *seen) error {
	bin := a.binOf(name)
	if bin == "" && a.bin != "" && under(a.bin, name) && !a.inside(name) {
		bin = a.bin // a folder above it, see Mkdir
	}
	switch link := one.info.Mode&fs.ModeSymlink != 0; {
	case one.err != nil:
		return one.err
	case bin != "" && !holdsBin(bin, at, one.info):
		return errForeign
	case link && (bin == "" || at == bin || !under(bin, at)):
		return ErrLink
	}
	return nil
}

// Root implements fsys.Rooted.
func (a *ElevatedAccess) Root() bool { return true }

// Can implements fsys.FS.
func (a *ElevatedAccess) Can(c fsys.Capability) bool { return c == fsys.CanRights }

// List implements fsys.FS.
func (a *ElevatedAccess) List(ctx context.Context, name string) (fsys.Listing, error) {
	look := func() error {
		if name == a.tree.root {
			return a.walk(ctx, fsys.OpList, true, name)
		}
		return a.enter(ctx, fsys.OpList, true, name)
	}
	a.turn.Lock()
	defer a.turn.Unlock()
	if err := look(); err != nil {
		return nil, err
	}
	all, err := a.files.List(ctx, name)
	if err != nil {
		return nil, err
	}
	if err := look(); err != nil { // it follows a link that came meanwhile
		_ = all.Close()
		return nil, err
	}
	return all, nil
}

// above reports whether a look at name needs no check: it is the folder or one above it, or with a trash anything
// outside, as Access allows it.
func (a *ElevatedAccess) above(name string) bool {
	return !a.inside(name) && (a.bin != "" || under(a.tree.root, name))
}

// Lstat implements fsys.FS.
func (a *ElevatedAccess) Lstat(ctx context.Context, name string) (info fsys.Info, err error) {
	if a.above(name) {
		return a.files.Lstat(ctx, name)
	}
	err = a.do(ctx, fsys.OpLstat, false, func() (err error) { info, err = a.files.Lstat(ctx, name); return err }, name)
	return info, err
}

// Stat implements fsys.FS.
func (a *ElevatedAccess) Stat(ctx context.Context, name string) (info fsys.Info, err error) {
	if a.above(name) {
		return a.files.Stat(ctx, name)
	}
	err = a.do(ctx, fsys.OpStat, true, func() (err error) { info, err = a.files.Stat(ctx, name); return err }, name)
	return info, err
}

// ReadLink implements fsys.FS.
func (a *ElevatedAccess) ReadLink(ctx context.Context, name string) (target string, err error) {
	if a.above(name) {
		return a.files.ReadLink(ctx, name)
	}
	err = a.do(ctx, fsys.OpReadLink, false, func() (err error) { target, err = a.files.ReadLink(ctx, name); return err }, name)
	return target, err
}

// Open implements fsys.FS. What it has opened has to look like what was at the path before, which a link that came
// meanwhile does not.
func (a *ElevatedAccess) Open(ctx context.Context, name string) (fsys.File, error) {
	if a.bin != "" && (name == accountsFile || name == mountsFile) {
		return a.openSystem(ctx, name)
	}
	a.turn.Lock()
	defer a.turn.Unlock()
	if err := a.enter(ctx, fsys.OpOpen, true, name); err != nil {
		return nil, err
	}
	was, err := a.files.Lstat(ctx, name)
	if err != nil {
		return nil, err
	}
	f, err := a.files.Open(ctx, name)
	if err != nil {
		return nil, err
	}
	is, err := f.Stat(ctx)
	if err == nil && (is.Mode != was.Mode || is.UID != was.UID || is.GID != was.GID) {
		err = &fsys.Error{Op: fsys.OpOpen, Path: name, Kind: fsys.ErrChanged}
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// filling is the content of a new file. The kit reads it once it has a file to fill, and gives that its name after the
// end of the content. Others may have their turn between the two, as that can take long.
type filling struct {
	io.Reader
	turn *sync.Mutex
	held bool
	look func() error
}

func (f *filling) Read(p []byte) (int, error) {
	if f.held {
		f.held = false
		f.turn.Unlock()
	}
	n, err := f.Reader.Read(p)
	if errors.Is(err, io.EOF) {
		f.held = true
		f.turn.Lock()
		if moved := f.look(); moved != nil {
			err = moved
		}
	}
	return n, err
}

// Create implements fsys.FS.
func (a *ElevatedAccess) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	look := func() error { return a.enter(ctx, fsys.OpCreate, false, name) }
	a.turn.Lock()
	f := &filling{Reader: content, turn: a.turn, held: true, look: look}
	defer func() {
		if f.held {
			a.turn.Unlock()
		}
	}()
	if err := look(); err != nil {
		return err
	}
	return a.files.Create(ctx, name, perm, f)
}

// The calls from here to Symlink are short, and a stop waits for their answer: without it nobody would know whether the
// service has done them. They end with the service.

// Rename implements fsys.FS.
func (a *ElevatedAccess) Rename(ctx context.Context, from, to string) error {
	return a.do(ctx, fsys.OpRename, false, func() error { return a.files.Rename(context.WithoutCancel(ctx), from, to) }, from, to)
}

// RenameOver implements fsys.FS.
func (a *ElevatedAccess) RenameOver(ctx context.Context, from, to string) error {
	return a.do(ctx, fsys.OpRename, false, func() error { return a.files.RenameOver(context.WithoutCancel(ctx), from, to) }, from, to)
}

// Remove implements fsys.FS.
func (a *ElevatedAccess) Remove(ctx context.Context, name string) error {
	return a.do(ctx, fsys.OpRemove, false, func() error { return a.files.Remove(context.WithoutCancel(ctx), name) }, name)
}

// Mkdir implements fsys.FS.
func (a *ElevatedAccess) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	enter := a.enter
	if a.bin != "" && under(a.bin, name) { // the trash may need the folders above it
		enter = a.walk
	}
	a.turn.Lock()
	defer a.turn.Unlock()
	if err := enter(ctx, fsys.OpMkdir, false, name); err != nil {
		return err
	}
	return a.files.Mkdir(context.WithoutCancel(ctx), name, perm)
}

// Symlink implements fsys.FS.
func (a *ElevatedAccess) Symlink(ctx context.Context, target, name string) error {
	return a.do(ctx, fsys.OpSymlink, false, func() error { return a.files.Symlink(context.WithoutCancel(ctx), target, name) }, name)
}

// Chmod implements fsys.FS.
func (a *ElevatedAccess) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	return a.do(ctx, fsys.OpChmod, true, func() error { return a.files.Chmod(ctx, name, mode) }, name)
}

// Chown implements fsys.FS.
func (a *ElevatedAccess) Chown(ctx context.Context, name string, uid, gid int) error {
	return a.do(ctx, fsys.OpChown, true, func() error { return a.files.Chown(ctx, name, uid, gid) }, name)
}

// SetModTime implements fsys.FS.
func (a *ElevatedAccess) SetModTime(ctx context.Context, name string, when time.Time) error {
	return a.do(ctx, fsys.OpSetModTime, true, func() error { return a.files.SetModTime(ctx, name, when) }, name)
}

// The other calls of fsys.FS are refused, as nothing needs them with more rights.

func refused(op fsys.Op, name string) error {
	return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrUnsupported}
}

// Home implements fsys.FS.
func (a *ElevatedAccess) Home(context.Context) (string, error) { return "", refused(fsys.OpHome, "") }

// Space implements fsys.FS.
func (a *ElevatedAccess) Space(_ context.Context, name string) (fsys.Space, error) {
	return fsys.Space{}, refused(fsys.OpSpace, name)
}

// Replace implements fsys.FS.
func (a *ElevatedAccess) Replace(_ context.Context, name string, _ fsys.Content, _ fsys.Version) (fsys.Info, error) {
	return fsys.Info{}, refused(fsys.OpReplace, name)
}

// Run implements fsys.FS. The kit asks macOS for its file systems with df, which needs no more rights.
func (a *ElevatedAccess) Run(ctx context.Context, cmd fsys.Command) (int, error) {
	if a.bin == "" || len(cmd.Args) == 0 || cmd.Args[0] != "df" {
		return 0, refused(fsys.OpRun, "")
	}
	own, err := device()
	if err != nil {
		return 0, err
	}
	return own.Run(ctx, cmd)
}
