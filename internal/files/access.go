package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
)

// ErrLink says that a link on the way leads somewhere else, such as out of the folder.
var ErrLink = errors.New("a link is in the way")

// errLinked is ErrLink on the way to an entry or folder that a person has chosen.
var errLinked = fmt.Errorf("%w: open the folder at its real place", ErrLink)

// tempPrefix begins the names of the files the kit fills before they appear.
const tempPrefix fsys.TempPrefix = ".qcrew-"

// device is the way of the kit to this machine, which reaches everything.
var device = sync.OnceValues(func() (*local.FS, error) { return local.New(local.Options{TempPrefix: tempPrefix}) })

// Access is the way for the operations of the kit into the folder of a Tree. The kit confines no path. Every call for an
// entry of the folder therefore goes through the open folder, as in the methods of Tree, and no link leads it out, also
// not one that another program puts in the way at that moment. A path that comes from a request goes through Path
// before the kit gets it.
//
// Only a move between the folder and a trash outside of it or in the home folder names both to the system. It follows a
// link that replaces a folder on the way right after the check.
//
// Nothing here replaces the content of a file: that is fsys.ErrUnsupported.
type Access struct {
	files fsys.FS
	tree  *Tree
	// root is the folder for the kit, without a link on the way, and info describes it.
	root string
	info fs.FileInfo
	// home is the trash in the home folder, empty for an access without a trash.
	home string
}

var _ fsys.FS = (*Access)(nil)

// Access returns the way of the kit into the folder. With trash the kit also reaches the trash of the user and may
// look at what lies outside of the folder to find it.
func (t *Tree) Access(ctx context.Context, trash bool) (*Access, error) {
	files, err := device()
	if err != nil {
		return nil, err
	}
	a := &Access{files: files, tree: t}
	at, err := fsys.AbsPath(t.dir)
	if err != nil {
		return nil, err
	}
	if a.root, err = fsys.RealPath(ctx, files, at); err != nil {
		a.root = at // Windows opens a folder below one it does not describe
	}
	if a.info, err = t.root.Stat("."); err != nil {
		return nil, err
	}
	if trash {
		home, err := files.Home(ctx)
		if err != nil {
			return nil, err
		}
		a.home = homeTrash(home)
	}
	return a, nil
}

// homeTrash is where the kit looks for the trash of the user. Windows has one on each drive instead.
func homeTrash(home string) string {
	if runtime.GOOS == "darwin" {
		return path.Join(home, ".Trash")
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !path.IsAbs(data) {
		data = path.Join(home, ".local/share")
	}
	return path.Join(data, "Trash")
}

// inTrash reports whether the kit works on its trash with name: the one in the home folder, or outside of the folder
// that of another disk. The folders above the one in the home folder may be links.
func (a *Access) inTrash(name string, change bool) bool {
	if a.home == "" {
		return false
	}
	if under(name, a.home) || !change && under(a.home, name) {
		return true
	}
	return !under(name, a.root) && (strings.Contains(name, "/.Trash/") || strings.Contains(name, "/.Trash-") ||
		strings.Contains(strings.ToLower(name), "/$recycle.bin/"))
}

// under reports whether name is dir or lies below it.
func under(name, dir string) bool {
	return name == dir || strings.HasPrefix(name, strings.TrimSuffix(dir, "/")+"/")
}

// Path is the path for the kit of the entry rel of the folder, without a link on the way. A link at its end stays.
func (a *Access) Path(rel string) (string, error) {
	name, err := a.tree.unlinked(rel)
	if err != nil {
		return "", err
	}
	return path.Join(a.root, name), nil
}

// unlinked is rel without a link on the way. What it names need not exist.
func (t *Tree) unlinked(rel string) (string, error) { return unlinked(t.root, rel) }

func unlinked(root links, rel string) (string, error) {
	if rel == "" {
		return "", ErrRoot
	}
	if _, err := Check(rel); err != nil {
		return "", err
	}
	dir, base := path.Split(rel)
	dir, err := resolve(root, strings.TrimSuffix(dir, "/"))
	if errors.Is(err, ErrOutside) {
		err = ErrLink
	}
	return path.Join(dir, base), err
}

// named is the path for the system of the entry rel, checked right before a call that cannot go through the folder.
func (a *Access) named(rel string) (string, error) {
	now, err := os.Stat(fsys.Native("", a.root))
	if err != nil {
		return "", err
	}
	if !os.SameFile(now, a.info) {
		return "", ErrLink
	}
	if rel == "." {
		return a.root, nil
	}
	return a.Path(rel)
}

// enter returns the path of name for the open folder, "." for the folder itself. It is empty for what lies outside
// and is allowed: the trash, and for a look the folders above, or with a trash everything.
func (a *Access) enter(ctx context.Context, op fsys.Op, name string, change bool) (string, error) {
	err := fsys.CheckPath(op, name)
	if err == nil {
		err = refusal(op, name, ctx.Err())
	}
	if err == nil && change {
		err = fsys.CheckName(a.files, op, name)
	}
	rel := "."
	switch {
	case err != nil:
		return "", err
	case name == a.root && !change:
	case a.inTrash(name, change):
		return "", nil
	case name != a.root && under(name, a.root):
		rel = a.rel(name)
		if _, err := Check(rel); err != nil {
			return "", refusal(op, name, err)
		}
	case !change && (a.home != "" || under(a.root, name)):
		return "", nil
	default:
		return "", refusal(op, name, ErrOutside)
	}
	return rel, refusal(op, name, fault("kit call"))
}

// kinds are the errors of the system as the kit knows them. The first one that fits counts.
var kinds = []struct {
	kind error
	of   []error
}{
	{fsys.ErrNotEmpty, notEmpty},
	{fsys.ErrNotExist, []error{fs.ErrNotExist, syscall.ENOTDIR, syscall.ELOOP}},
	{fsys.ErrExist, []error{fs.ErrExist}},
	{fsys.ErrPermission, []error{fs.ErrPermission}},
	{fsys.ErrNoSpace, noRoom},
	{fsys.ErrInUse, inUse},
	{fsys.ErrUnsupported, []error{otherDevice, errors.ErrUnsupported, ErrKind}},
	{fsys.ErrInvalid, append([]error{syscall.EINVAL, ErrOutside, ErrLink, ErrRoot}, badName...)},
}

// refusal is err as the kit knows it.
func refusal(op fsys.Op, name string, err error) error {
	var done *fsys.Error
	if err == nil || errors.As(err, &done) {
		return err
	}
	out := &fsys.Error{Op: op, Path: name, Err: err}
	for _, k := range kinds {
		if slices.ContainsFunc(k.of, func(e error) bool { return errors.Is(err, e) }) {
			out.Kind = k.kind
			break
		}
	}
	return out
}

// failed is refusal for a call on entries of the folder.
func (a *Access) failed(op fsys.Op, name string, err error, rels ...string) error {
	var own callerError
	if errors.As(err, &own) {
		return own.error
	}
	out := refusal(op, name, err)
	var known *fsys.Error
	if errors.As(out, &known) && known.Kind == nil {
		// The error for a link that leads out has no name.
		for _, rel := range rels {
			if _, err := a.tree.resolve(rel); errors.Is(err, ErrOutside) {
				return refusal(op, name, ErrLink)
			}
		}
	}
	return out
}

// Can leaves out what is refused here. Only the trash needs commands, which nothing confines, to learn about the user.
func (a *Access) Can(c fsys.Capability) bool {
	return (c != fsys.CanRun || a.home != "") && a.files.Can(c)
}

// Run implements fsys.FS.
func (a *Access) Run(ctx context.Context, cmd fsys.Command) (int, error) {
	if !a.Can(fsys.CanRun) {
		return 0, &fsys.Error{Op: fsys.OpRun, Kind: fsys.ErrUnsupported}
	}
	return a.files.Run(ctx, cmd)
}

// Home implements fsys.FS.
func (a *Access) Home(ctx context.Context) (string, error) { return a.files.Home(ctx) }
