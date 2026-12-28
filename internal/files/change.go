package files

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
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
	if dir {
		return "", changeError(t.root.Mkdir(name, 0o777))
	}
	f, err := t.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		if _, there := t.root.Lstat(name); there == nil { // Windows says something else about a folder
			return "", ErrExists
		}
		return "", changeError(err)
	}
	return hashOf(nil), f.Close()
}

func changeError(err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return ErrExists
	case errors.Is(err, fs.ErrPermission):
		return ErrReadOnly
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
	info, err := t.root.Lstat(from)
	if err != nil || to == from {
		return to, err
	}
	there, err := t.root.Lstat(to)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", err
	case !strings.EqualFold(path.Base(from), newName) || !os.SameFile(info, there) || t.hasEntry(path.Dir(to), newName):
		return "", ErrExists
	default:
		return to, changeError(t.root.Rename(from, to))
	}
	return to, t.move(from, to, info)
}

// move renames to a free name. For a file, a link to it takes the name first where the system can: that fails
// if another program has taken the name meanwhile, which a rename would replace.
// shortcut: folders and links, and file systems without hard links, keep that moment.
func (t *Tree) move(from, to string, info fs.FileInfo) error {
	if info.Mode().IsRegular() {
		err := t.root.Link(from, to)
		if errors.Is(err, fs.ErrExist) {
			return ErrExists
		}
		if err == nil {
			if err = t.root.Remove(from); err != nil {
				_ = t.root.Remove(to)
			}
			return changeError(err)
		}
	}
	return changeError(t.root.Rename(from, to))
}

// hasEntry reports whether the folder lists exactly this name.
func (t *Tree) hasEntry(dir, name string) bool {
	f, _, err := t.open(dir, true)
	if err != nil {
		return true // unknown: refuse
	}
	defer func() { _ = f.Close() }()
	names, err := f.Readdirnames(-1)
	return err != nil || slices.Contains(names, name)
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
