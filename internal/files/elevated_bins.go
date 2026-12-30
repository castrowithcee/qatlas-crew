package files

import (
	"context"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// The trash of root. Others may have prepared one, such as on a disk that was lent or in a file system they run
// themselves. So with more rights only one counts that nobody but root can touch.

const (
	accountsFile = "/etc/passwd"
	mountsFile   = "/proc/self/mounts"
	// maxSystemText bounds what is read of these.
	maxSystemText = 4 << 20
)

var errForeign = trash.ErrForeign

// rootTrash is where the kit looks for the trash in the home folder of root.
func (e *Elevated) rootTrash(ctx context.Context) (string, error) {
	text, err := readText(ctx, e.files, accountsFile)
	if err != nil {
		return "", err
	}
	home := "/root"
	for line := range strings.Lines(text) {
		if fields := strings.Split(line, ":"); len(fields) > 5 && fields[2] == "0" && path.IsAbs(fields[5]) {
			home = path.Clean(fields[5])
			break
		}
	}
	if _, err := e.files.Lstat(ctx, "/System/Library/CoreServices"); err == nil { // macOS
		return path.Join(home, ".Trash"), nil
	}
	return path.Join(home, ".local/share/Trash"), nil
}

func readText(ctx context.Context, files fsys.FS, name string) (string, error) {
	f, err := files.Open(ctx, name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	text, err := io.ReadAll(io.NewSectionReader(fsys.ReaderAt(ctx, f), 0, maxSystemText))
	return string(text), err
}

// binOf is the trash of root that name is or lies in, "" for none. Outside of the home folder of root it has one of two
// names at the top of its file system.
func (a *ElevatedAccess) binOf(name string) string {
	if a.bin == "" {
		return ""
	}
	if under(name, a.bin) {
		return a.bin
	}
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if part == ".Trash-0" {
			return strings.Join(parts[:i+1], "/")
		}
		if part == ".Trash" && i+1 < len(parts) && parts[i+1] == "0" {
			return strings.Join(parts[:i+2], "/")
		}
	}
	return ""
}

// holdsBin reports whether at, a folder on the way to an entry of the trash bin or in it, leaves the trash to root.
// What lies in the trash may belong to anybody, as nobody else gets there.
func holdsBin(bin, at string, info fsys.Info) bool {
	inner := path.Base(bin) != ".Trash" && (at == bin+"/files" || at == bin+"/info")
	return !inner && !under(bin, at) || info.UID == 0 && closed(info)
}

// closed reports that nobody but the owner and root can put something else in the place of what a folder holds.
func closed(info fsys.Info) bool {
	mode := info.Mode
	if mode&fs.ModeSymlink != 0 || mode&fs.ModeSticky != 0 {
		return true
	}
	return mode&0o002 == 0 && (mode&0o020 == 0 || info.GID == 0)
}

// openSystem opens a file of the system that says where a trash of root may be. A file system that another user runs
// can answer each look as it likes, so none there counts.
func (a *ElevatedAccess) openSystem(ctx context.Context, name string) (fsys.File, error) {
	if name != mountsFile {
		return a.files.Open(ctx, name)
	}
	text, err := readText(ctx, a.files, name)
	if err != nil {
		return nil, err
	}
	lines := slices.DeleteFunc(strings.SplitAfter(text, "\n"), byOthers)
	return systemText{strings.NewReader(strings.Join(lines, ""))}, nil
}

// byOthers reports whether a line of the mounts is about a file system that another user runs.
func byOthers(line string) bool {
	fields := strings.Fields(line)
	if len(fields) < 4 || !strings.HasPrefix(fields[2], "fuse") {
		return false
	}
	for option := range strings.SplitSeq(fields[3], ",") {
		if id, ok := strings.CutPrefix(option, "user_id="); ok {
			return id != "0"
		}
	}
	return true
}

// systemText is a text as a file.
type systemText struct{ *strings.Reader }

// ReadAt implements fsys.File.
func (t systemText) ReadAt(_ context.Context, p []byte, off int64) (int, error) {
	return t.Reader.ReadAt(p, off)
}

// Stat implements fsys.File.
func (t systemText) Stat(context.Context) (fsys.Info, error) {
	return fsys.Info{Size: t.Size(), Mode: 0o444}, nil
}

// Close implements fsys.File.
func (t systemText) Close() error { return nil }

// erasing is ElevatedAccess while an entry is deleted for good with all it holds. Each folder belongs to root alone
// before it is read, so that from then on nobody can put a link into it.
type erasing struct {
	*ElevatedAccess
	on  atomic.Bool // whether anything is deleted yet, as an undo looks around before
	mu  sync.Mutex
	was []lockedFolder // one after those above it
}

type lockedFolder struct {
	name string
	info fsys.Info
}

// List implements fsys.FS.
func (e *erasing) List(ctx context.Context, name string) (fsys.Listing, error) {
	info, err := e.Lstat(ctx, name)
	if err != nil {
		return nil, err
	}
	if e.on.Load() && info.Mode.IsDir() && (info.UID != 0 || info.Mode.Perm()&0o077 != 0) {
		e.lock(ctx, name, info)
	}
	return e.ElevatedAccess.List(ctx, name)
}

// lock is no condition: not every file system knows owners.
func (e *erasing) lock(ctx context.Context, name string, info fsys.Info) {
	if e.Chown(ctx, name, 0, 0) != nil {
		return
	}
	e.mu.Lock()
	e.was = append(e.was, lockedFolder{name, info})
	e.mu.Unlock()
	_ = e.Chmod(ctx, name, 0o700)
}

// unlockTime bounds the way back for what is left.
const unlockTime = time.Second

// unlock gives the folders that are left their owner and permissions again.
func (e *erasing) unlock(ctx context.Context) {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), unlockTime)
	defer stop()
	for _, one := range slices.Backward(e.was) {
		now, err := e.Lstat(ctx, one.name)
		if err != nil || !now.Mode.IsDir() || now.UID != 0 {
			continue
		}
		if e.Chown(ctx, one.name, one.info.UID, one.info.GID) == nil {
			_ = e.Chmod(ctx, one.name, one.info.Mode)
		}
	}
}

// erase deletes the entry at name for good. It deletes a link and never what that leads to.
func (a *ElevatedAccess) erase(ctx context.Context, name string) error {
	return a.erasing(ctx, func(e *erasing) error { return trash.Erase(ctx, e, name) })
}

func (a *ElevatedAccess) erasing(ctx context.Context, fn func(*erasing) error) error {
	e := &erasing{ElevatedAccess: a}
	e.on.Store(true)
	err := fn(e)
	if err != nil {
		e.unlock(ctx)
	}
	return err
}

// forGood says that the kit deletes from now on what way takes back. leftOver is for what of it stays.
func forGood(way reach) {
	if e, ok := way.(*erasing); ok {
		e.on.Store(true)
	}
}

func leftOver(ctx context.Context, way reach) {
	if e, ok := way.(*erasing); ok {
		e.unlock(ctx)
	}
}
