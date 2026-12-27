package remotefs

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
)

// The bounds of what a server says and of what is asked.
const (
	maxLinks    = 40
	maxParts    = 1000 // names of one path, also while links are resolved
	maxName     = 255
	maxTarget   = 32 << 10
	maxRevision = 100
)

var errUnreadable = errors.New("the server there cannot read the file or folder")

// refused turns what a server says about an entry into an error. The text itself is untrusted and left out.
func refused(reason string) error {
	switch reason {
	case exchange.Reason(fs.ErrNotExist):
		return fs.ErrNotExist
	case exchange.Reason(fs.ErrPermission):
		return fs.ErrPermission
	}
	return errUnreadable
}

// named reports that a server can be asked about a name. It refuses the others by itself in part only, and would
// walk the whole tree of a folder that it does not tell about.
func named(part string) bool {
	return len(part) <= maxName && utf8.ValidString(part) && !strings.ContainsFunc(part, unicode.IsControl)
}

// resolve returns the path of what name leads to, without any link on the way, and whether that is a folder. A
// name that would leave the folder does not exist.
func (f *FS) resolve(ctx context.Context, name string) (string, bool, error) {
	if !fs.ValidPath(name) {
		return "", false, fs.ErrInvalid
	}
	var done []string
	todo, links := strings.Split(name, "/"), 0
	for len(todo) > 0 {
		if len(done)+len(todo) > maxParts {
			return "", false, fs.ErrNotExist
		}
		part := todo[0]
		todo = todo[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(done) == 0 {
				return "", false, fs.ErrNotExist
			}
			done = done[:len(done)-1] // done holds real folders only
			continue
		}
		kind, err := f.kind(ctx, path.Join(done...), part)
		if err != nil {
			return "", false, err
		}
		switch {
		case kind == api.FileKindDir:
			done = append(done, part)
		case kind == api.FileKindFile && len(todo) == 0:
			return path.Join(append(done, part)...), false, nil
		case kind == api.FileKindLink && links < maxLinks:
			target, err := f.target(ctx, path.Join(append(done, part)...))
			if err != nil {
				return "", false, err
			}
			links++
			todo = append(strings.Split(target, "/"), todo...)
		default:
			return "", false, fs.ErrNotExist
		}
	}
	if len(done) == 0 {
		return "", true, f.rootThere(ctx)
	}
	return path.Join(done...), true, nil
}

// target is where the link at rel points, relative to its folder.
func (f *FS) target(ctx context.Context, rel string) (string, error) {
	e, err := f.entry(ctx, rel)
	switch {
	case err != nil:
		return "", err
	case e.Reason != "":
		return "", refused(e.Reason)
	case e.Kind != api.FileKindLink:
		return "", ErrChanged
	case e.Target == "" || len(e.Target) > maxTarget:
		return "", fs.ErrNotExist
	}
	// Absolute, also with the drive of Windows, which a server there writes with "/" between the names.
	windows := !strings.HasPrefix(f.root, "/")
	if strings.HasPrefix(e.Target, "/") || windows && (strings.HasPrefix(e.Target, `\`) || strings.Contains(e.Target, ":")) {
		return "", fs.ErrNotExist
	}
	return e.Target, nil
}
