package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
)

var (
	// ErrExists refuses to replace what has the name already.
	ErrExists = errors.New("there is an entry of that name already")
	// ErrName refuses a name that a system could not hold as it is.
	ErrName = errors.New("not a usable name")
	// ErrNotEmpty refuses to remove a folder with entries unless that is asked for.
	ErrNotEmpty = errors.New("the folder is not empty")
	// ErrRoot refuses to change the folder itself.
	ErrRoot = errors.New("the folder itself cannot be changed")
)

// maxName is the longest name of an entry in bytes.
const maxName = 255

// reserved are the device names of Windows, which take any extension.
var reserved = []string{
	"CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$",
	"COM0", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "COM¹", "COM²", "COM³",
	"LPT0", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9", "LPT¹", "LPT²", "LPT³",
}

// checkNew returns rel as the name of an entry to be made.
func checkNew(rel string) (string, error) {
	if rel == "" {
		return "", ErrRoot
	}
	name, err := Check(rel)
	if err != nil {
		return "", err
	}
	if !usableName(path.Base(name), runtime.GOOS == "windows") {
		return "", ErrName
	}
	return name, nil
}

func usableName(name string, windows bool) bool {
	if name == "" || name == "." || name == ".." || len(name) > maxName || !utf8.ValidString(name) ||
		strings.ContainsFunc(name, unicode.IsControl) || strings.ContainsRune(name, '/') {
		return false
	}
	if !windows {
		return true
	}
	stem, _, _ := strings.Cut(name, ".")
	return !strings.ContainsAny(name, `<>:"\|?*`) && !strings.HasSuffix(name, ".") &&
		!strings.HasSuffix(name, " ") && !slices.Contains(reserved, strings.ToUpper(strings.TrimRight(stem, " ")))
}

// UsableName reports whether this system can hold an entry of that name.
func UsableName(name string) bool { return usableName(name, runtime.GOOS == "windows") }

// Create makes an empty file, or with dir a folder, and returns the revision of the file.
func (t *Tree) Create(rel string, dir bool) (string, error) {
	name, err := checkNew(rel)
	if err != nil {
		return "", err
	}
	writes.Lock()
	defer writes.Unlock()
	ctx := context.Background()
	a, err := t.Access(ctx, false)
	if err != nil {
		return "", err
	}
	if t.change, err = create(ctx, a, name, dir); err != nil || dir {
		return "", err
	}
	return hashOf(nil), nil
}

func create(ctx context.Context, way reach, rel string, dir bool) (*Change, error) {
	at, err := way.Path(rel)
	if err != nil {
		return nil, changeError(err)
	}
	host := fileops.Host{Files: way, Journal: &fileops.Journal{}}
	make := host.CreateFile
	if dir {
		make = host.CreateFolder
	}
	if err := make(ctx, path.Dir(at), path.Base(at)); err != nil {
		return nil, changeError(err)
	}
	return changed(ctx, way, host.Journal, "", rel), nil
}

func changeError(err error) error {
	switch {
	case errors.Is(err, fs.ErrExist), errors.Is(err, fsys.ErrExist):
		return ErrExists
	case errors.Is(err, fs.ErrPermission), errors.Is(err, fsys.ErrPermission):
		return ErrDenied
	case errors.Is(err, otherDevice):
		return ErrApart
	}
	return err
}

// Rename gives the entry rel another name in its folder and returns its new path. A link is renamed, not what
// it leads to. Nothing that has the name is replaced; a change of only the case is the same entry where the
// system does not tell the two apart.
func (t *Tree) Rename(rel, newName string) (string, error) {
	if rel == "" {
		return "", ErrRoot
	}
	from, err := Check(rel)
	if err != nil {
		return "", err
	}
	if !usableName(newName, runtime.GOOS == "windows") {
		return "", ErrName
	}
	to := path.Join(path.Dir(from), newName)
	writes.Lock()
	defer writes.Unlock()
	if _, err := t.root.Lstat(from); err != nil || to == from {
		return to, err
	}
	ctx := context.Background()
	a, err := t.Access(ctx, false)
	if err != nil {
		return "", err
	}
	if t.change, err = rename(ctx, a, from, to); err != nil {
		return "", err
	}
	return to, nil
}

// rename gives the entry from the path to in the same folder.
func rename(ctx context.Context, way reach, from, to string) (*Change, error) {
	at, err := way.Path(from)
	if err != nil {
		return nil, changeError(err)
	}
	host := fileops.Host{Files: way, Journal: &fileops.Journal{}}
	if err := host.Rename(ctx, at, path.Base(to)); err != nil {
		return nil, changeError(err)
	}
	return changed(ctx, way, host.Journal, from, to), nil
}

// rename gives the entry from the path to and replaces nothing. A change of only the case is the same entry where the
// system does not tell the two apart.
func (t *Tree) rename(from, to string) error {
	info, err := t.root.Lstat(from)
	if err != nil {
		return err
	}
	if info.IsDir() && from != to && under(to, from) {
		return syscall.EINVAL
	}
	there, err := t.root.Lstat(to)
	switch {
	case err == nil && (!os.SameFile(info, there) || t.hasEntry(path.Dir(to), path.Base(to))):
		return fs.ErrExist
	case err == nil:
		return t.root.Rename(from, to)
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if err := fault("kit rename"); err != nil {
		return err
	}
	return t.shift(from, to, info)
}

// hasEntry reports whether the folder lists exactly this name.
func (t *Tree) hasEntry(dir, name string) bool {
	if dir == "." {
		dir = ""
	}
	f, _, err := t.open(dir, true)
	if err != nil {
		return true // unknown: refuse
	}
	defer func() { _ = f.Close() }()
	names, err := f.Readdirnames(-1)
	return err != nil || slices.Contains(names, name)
}

// move is shift with the errors of this package.
func (t *Tree) move(from, to string, info fs.FileInfo) error {
	return changeError(t.shift(from, to, info))
}

// shift renames to a free name. For a file, a link to it takes the name first where the system can: that fails
// if another program has taken the name meanwhile, which a rename would replace.
// shortcut: folders and links, and file systems without hard links, keep that moment.
func (t *Tree) shift(from, to string, info fs.FileInfo) error {
	if info.Mode().IsRegular() {
		err := t.root.Link(from, to)
		if errors.Is(err, fs.ErrExist) {
			return err
		}
		if err == nil {
			if err = t.root.Remove(from); err != nil {
				_ = t.root.Remove(to)
			}
			return err
		}
	}
	return t.root.Rename(from, to)
}

// Inside is how much a folder holds, at all depths.
type Inside struct {
	Files, Folders int // links count as files
	// More says that there is more than was counted.
	More bool
}

// Count looks into the folder rel. A file or a link holds nothing.
func (t *Tree) Count(rel string) (Inside, error) {
	var in Inside
	name, err := Check(rel)
	if err != nil {
		return in, err
	}
	info, err := t.root.Lstat(name)
	if err != nil || !info.IsDir() {
		return in, err
	}
	err = fs.WalkDir(t.root.FS(), name, func(p string, d fs.DirEntry, err error) error {
		switch {
		case p == name:
			return err
		case in.Files+in.Folders >= maxEntries:
			in.More = true
			return fs.SkipAll
		case d.IsDir():
			in.Folders++
		default:
			in.Files++
		}
		if err != nil { // a folder that cannot be read
			in.More = true
		}
		return nil
	})
	return in, err
}

// Remove removes a file, a link without what it leads to, or a folder. A folder with entries only with all,
// else ErrNotEmpty.
func (t *Tree) Remove(rel string, all bool) error {
	if rel == "" {
		return ErrRoot
	}
	name, err := Check(rel)
	if err != nil {
		return err
	}
	writes.Lock()
	defer writes.Unlock()
	info, err := t.root.Lstat(name)
	if err != nil {
		return err
	}
	return t.remove(name, info, all)
}

// remove is Remove for the entry name, which info describes. The caller holds writes.
func (t *Tree) remove(name string, info fs.FileInfo, all bool) error {
	if info.IsDir() && all {
		if !mayChange(fsys.Native("", path.Join(t.dir, path.Dir(name)))) { // or all it holds would go and it would stay
			return ErrDenied
		}
		return changeError(t.root.RemoveAll(name))
	}
	err := t.root.Remove(name) // refuses a folder with entries
	if err != nil && info.IsDir() {
		if in, cerr := t.Count(name); cerr == nil && in.Files+in.Folders > 0 {
			return ErrNotEmpty
		}
	}
	return changeError(err)
}
