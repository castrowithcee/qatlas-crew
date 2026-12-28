//go:build unix

package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

const rightsByHand = "Run 'ls -ld' on it. All is well if it is yours and only you can write to it."

// chmod is one change of rights within the data folder.
type chmod struct {
	path string
	mode fs.FileMode
	open bool // others can read or change it
}

// wanted returns the change that path needs, nil if none. A folder is for its owner alone. A file only has to be
// readable and writable by its owner and by nobody else writable, its folder protects the rest.
func wanted(path string, info fs.FileInfo) *chmod {
	mode := info.Mode().Perm()
	var want fs.FileMode
	if info.IsDir() {
		want = mode&^0o077 | 0o700
	} else {
		want = mode&^0o022 | 0o600
	}
	if want == mode {
		return nil
	}
	return &chmod{path: path, mode: want, open: mode&^want != 0 && mode&0o600 == 0o600 && (!info.IsDir() || mode&0o100 != 0)}
}

func (d Deps) checkRights() []kit.Finding {
	const subject = "rights in the data folder"
	var changes []chmod
	var bad []string // what no chmod can mend
	var skipped []string
	for i, path := range append(d.Layout.Dirs(), d.Layout.ConfigFile()) {
		info, err := os.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			skipped = append(skipped, clean(path)+" cannot be looked at")
		case info.Mode()&fs.ModeSymlink != 0:
			skipped = append(skipped, clean(path)+" is a link, which is not followed")
			if i == 0 { // everything else is behind it
				return unchecked(subject, skipped[0], rightsByHand)
			}
		case !ownedByUs(info):
			bad = append(bad, clean(path)+" belongs to another user")
		default:
			if c := wanted(path, info); c != nil {
				changes = append(changes, *c)
			}
		}
	}
	var out []kit.Finding
	if len(changes) > 0 {
		out = append(out, rightsFinding(changes)...)
	}
	if len(bad) > 0 {
		f := problem(kit.SeverityError, subject, strings.Join(bad, ", "), "Give these back to your user, for example with sudo chown.")[0]
		f.ID = "rights.owner"
		out = append(out, f)
	}
	if len(skipped) > 0 {
		f := unchecked(subject, strings.Join(skipped, ", "), rightsByHand)[0]
		f.ID = "rights.skipped"
		out = append(out, f)
	}
	return out
}

func rightsFinding(changes []chmod) []kit.Finding {
	severity := kit.SeverityWarning
	var causes, steps []string
	for _, c := range changes {
		why := " is open to other users"
		if !c.open {
			severity, why = kit.SeverityError, " cannot be used by you"
		}
		causes = append(causes, clean(c.path)+why)
		steps = append(steps, fmt.Sprintf("chmod %04o %s", c.mode, remote.Word(clean(c.path))))
	}
	return []kit.Finding{{
		ID: "rights", Severity: severity, Subject: "rights in the data folder", Cause: strings.Join(causes, ", "),
		NextStep: "Run: " + strings.Join(steps, "; "),
		Repair: &kit.Repair{
			Summary: "Set the rights in the data folder", Display: steps,
			Run: func(context.Context) error { return setRights(changes) },
		},
	}}
}

func ownedByUs(info fs.FileInfo) bool {
	s, ok := info.Sys().(*syscall.Stat_t)
	return !ok || int(s.Uid) == os.Geteuid()
}

// setRights changes each path itself and never what a link points to.
func setRights(changes []chmod) error {
	var errs []error
	for _, c := range changes {
		errs = append(errs, setMode(c.path, c.mode))
	}
	return errors.Join(errs...)
}

func setMode(path string, mode fs.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s is a link now, it was left alone", clean(path))
	}
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrPermission) {
		return os.Chmod(path, mode) // unreadable, so it cannot be opened first
	}
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Chmod(mode)
}
