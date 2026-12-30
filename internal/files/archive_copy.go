package files

import (
	"context"
	"io/fs"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/archivefs"
)

// The most that can be copied out of archives at once. A test lowers them.
var (
	maxUnpackedBytes   int64 = 4 << 30
	maxUnpackedEntries       = 100_000
)

// unpacked is the way to copy entries out of an archive. What the archive claims about owners and special bits is
// not taken over, and no link of it leads out of base, the folder that holds the chosen entry.
type unpacked struct {
	*archivefs.FS
	base string
}

// harmless is info without what only the archive claims. A folder stays usable, and only its owner may write.
func harmless(info fsys.Info) fsys.Info {
	info.UID, info.GID, info.User, info.Group = -1, -1, "", ""
	info.Mode &^= fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky | 0o022
	if info.Mode.IsDir() {
		info.Mode |= 0o700
	} else {
		info.Mode |= 0o600
	}
	return info
}

// List implements fsys.FS.
func (u unpacked) List(ctx context.Context, name string) (fsys.Listing, error) {
	l, err := u.FS.List(ctx, name)
	if err != nil {
		return nil, err
	}
	return harmlessListing{l}, nil
}

type harmlessListing struct{ fsys.Listing }

func (l harmlessListing) Next(ctx context.Context) ([]fsys.Info, error) {
	part, err := l.Listing.Next(ctx)
	for i := range part {
		part[i] = harmless(part[i])
	}
	return part, err
}

// Stat implements fsys.FS.
func (u unpacked) Stat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := u.FS.Stat(ctx, name)
	return harmless(info), err
}

// Lstat implements fsys.FS.
func (u unpacked) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := u.FS.Lstat(ctx, name)
	return harmless(info), err
}

// Open implements fsys.FS.
func (u unpacked) Open(ctx context.Context, name string) (fsys.File, error) {
	f, err := u.FS.Open(ctx, name)
	if err != nil {
		return nil, err
	}
	return harmlessFile{f}, nil
}

type harmlessFile struct{ fsys.File }

func (f harmlessFile) Stat(ctx context.Context) (fsys.Info, error) {
	info, err := f.File.Stat(ctx)
	return harmless(info), err
}

// ReadLink implements fsys.FS.
func (u unpacked) ReadLink(ctx context.Context, name string) (string, error) {
	target, err := u.FS.ReadLink(ctx, name)
	if err == nil && !staysBelow(strings.TrimPrefix(path.Dir(name), u.base), target) {
		return "", &fsys.Error{Op: fsys.OpReadLink, Path: name, Err: ErrArchiveLink}
	}
	return target, err
}

// staysBelow reports whether a link to target in the folder dir stays below the folder that dir is below. ".." may
// only lead the way: behind a name it could follow another link out.
func staysBelow(dir, target string) bool {
	if target == "" || path.IsAbs(target) || strings.ContainsAny(target, `\:`) {
		return false
	}
	depth := len(strings.FieldsFunc(dir, func(r rune) bool { return r == '/' }))
	named := false
	for _, part := range strings.Split(target, "/") {
		switch part {
		case "..":
			if depth--; named || depth < 0 {
				return false
			}
		case "", ".":
		default:
			named = true
		}
	}
	return true
}

// size adds what the entry name and all below it hold, and reports whether the sum is still within the limits.
func (c *TransferCount) size(ctx context.Context, files fsys.FS, name string) bool {
	info, err := files.Lstat(ctx, name)
	if err != nil {
		return true // told by the copying itself
	}
	todo := []string{name}
	c.Entries++
	c.Bytes += max(info.Size, 0)
	for len(todo) > 0 && c.within() {
		dir := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		found, err := fsys.Entries(ctx, files, dir)
		if err != nil {
			continue // told by the copying itself
		}
		for one, info := range found {
			c.Entries++
			if info.Mode.IsDir() {
				todo = append(todo, path.Join(dir, one))
			} else {
				c.Bytes += max(info.Size, 0)
			}
			if !c.within() {
				break
			}
		}
	}
	return c.within()
}

func (c *TransferCount) within() bool {
	return c.Entries <= maxUnpackedEntries && c.Bytes >= 0 && c.Bytes <= maxUnpackedBytes
}
