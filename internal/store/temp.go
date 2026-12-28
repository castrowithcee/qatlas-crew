package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Tmp holds the temporary folders of terminals. It is not created on its own,
// and unlike Dirs never through a link.
func (l Layout) Tmp() string { return filepath.Join(l.Root, "tmp") }

// TempPathMax bounds the path of a temporary folder: programs make Unix sockets
// below it, whose paths may only have about 100 bytes.
const TempPathMax = 70

var (
	errTempForeign = errors.New("not a folder of this user")
	errTempLong    = errors.New("the path would be too long for sockets")
)

// paneName is what follows the session in the name of a folder.
var paneName = regexp.MustCompile(`^pn_[0-9a-z]+$`)

// Temp are the temporary folders of the terminals of one session below Dir,
// which is Layout.Tmp. All changes go through a root opened on Dir, so that no
// link leads outside of it.
type Temp struct{ Dir, Session string }

// prefix tells the folders of sessions apart, on file systems that ignore case
// too.
func (t Temp) prefix() string {
	sum := sha256.Sum256([]byte(t.Session))
	return hex.EncodeToString(sum[:8]) + "-"
}

// Path is where the folder of the pane is, whether it is there or not.
func (t Temp) Path(pane string) string { return filepath.Join(t.Dir, t.prefix()+pane) }

// root opens Dir, unless it is a link, a junction or another user's.
func (t Temp) root() (*os.Root, error) {
	before, err := os.Lstat(t.Dir)
	if err != nil {
		return nil, err
	}
	if before.Mode().Type() != fs.ModeDir || !ownedByUser(before) {
		return nil, errTempForeign
	}
	r, err := os.OpenRoot(t.Dir)
	if err != nil {
		return nil, err
	}
	if opened, err := r.Stat("."); err != nil || !os.SameFile(before, opened) {
		_ = r.Close()
		return nil, errTempForeign
	}
	return r, nil
}

// folder reports whether name is a real folder of this user.
func folder(r *os.Root, name string) error {
	info, err := r.Lstat(name)
	if err != nil {
		return err
	}
	if info.Mode().Type() != fs.ModeDir || !ownedByUser(info) {
		return errTempForeign
	}
	return nil
}

// Create makes the folder of the pane, readable only by this user, and returns
// its path of at most maxPath bytes. A folder that is there already is kept.
func (t Temp) Create(pane string, maxPath int) (string, error) {
	path := t.Path(pane)
	if !filepath.IsAbs(path) || !paneName.MatchString(pane) {
		return "", errTempForeign
	}
	if len(path) > maxPath {
		return "", errTempLong
	}
	if err := os.MkdirAll(filepath.Dir(t.Dir), 0o700); err != nil {
		return "", err
	}
	if err := os.Mkdir(t.Dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	r, err := t.root()
	if err != nil {
		return "", err
	}
	defer r.Close()
	name := filepath.Base(path)
	if err := r.Mkdir(name, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	if err := folder(r, name); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return path, nil // the access rights of the user profile hold
	}
	return path, errors.Join(r.Chmod(".", 0o700), r.Chmod(name, 0o700))
}

// Usable returns the path of the folder of the pane if it is a real folder, as
// is Dir, else "".
func (t Temp) Usable(pane string) string {
	r, err := t.root()
	if err != nil {
		return ""
	}
	defer r.Close()
	if folder(r, t.prefix()+pane) != nil {
		return ""
	}
	return t.Path(pane)
}

// Panes returns the panes of this session that have a folder. Other entries,
// those of other sessions among them, are not named.
func (t Temp) Panes() []string {
	r, err := t.root()
	if err != nil {
		return nil
	}
	defer r.Close()
	entries, err := fs.ReadDir(r.FS(), ".")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		pane, ours := strings.CutPrefix(e.Name(), t.prefix())
		if ours && paneName.MatchString(pane) && folder(r, e.Name()) == nil {
			out = append(out, pane)
		}
	}
	return out
}

// Remove removes the folder of the pane with all in it. Links in it are removed,
// not followed. A link in the place of the folder or of Dir stays. An error
// means that something is left: ErrTempInUse for a folder that is used, else
// for example a file that is open on Windows.
func (t Temp) Remove(pane string) error {
	if !paneName.MatchString(pane) {
		return errTempForeign
	}
	r, err := t.root()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer r.Close()
	name := t.prefix() + pane
	switch err := folder(r, name); {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	}
	if err := prepare(r, t.Dir, name, false); err != nil {
		return err
	}
	if err = r.RemoveAll(name); err != nil && runtime.GOOS == "windows" {
		if err = prepare(r, t.Dir, name, true); err == nil {
			err = r.RemoveAll(name)
		}
	}
	return err
}
