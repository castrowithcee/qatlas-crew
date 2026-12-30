package files

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/archivefs"
)

var (
	// ErrInArchive refuses every change in an archive.
	ErrInArchive = errors.New("an archive is read only")
	// ErrArchiveDamaged means that the content of an archive cannot be read.
	ErrArchiveDamaged = errors.New("the archive is damaged")
	// ErrArchivePassword means that an entry needs a password.
	ErrArchivePassword = errors.New("the archive is protected by a password")
	// ErrArchiveTooLarge means that an archive, or what is wanted of it, goes beyond the limits.
	ErrArchiveTooLarge = errors.New("the archive is too large")
	// ErrArchiveLink keeps a link that would lead out of what is copied from an archive.
	ErrArchiveLink = errors.New("the link leads out of the archive")
)

// ArchiveErrors are the errors that say what is wrong with an archive.
var ArchiveErrors = []error{ErrInArchive, ErrArchiveDamaged, ErrArchivePassword, ErrArchiveTooLarge, ErrArchiveLink}

var archiveEndings = []string{".zip", ".tar", ".tar.gz", ".tgz"}

// IsArchiveName reports whether a file of that name can be opened like a folder.
func IsArchiveName(name string) bool {
	name = strings.ToLower(name)
	for _, end := range archiveEndings {
		if strings.HasSuffix(name, end) {
			return true
		}
	}
	return false
}

// splitArchive splits rel at the archive on its way, the first file with the name of one. With folder the archive
// itself counts too. describe says what a prefix of rel leads to.
func splitArchive(rel string, folder bool, describe func(prefix string) (fs.FileMode, error)) (archive, inner string, ok bool) {
	parts := strings.Split(rel, "/")
	// All of rel first: what follows the archive is joined to it.
	if slices.ContainsFunc(parts, func(part string) bool {
		return part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0)
	}) {
		return "", "", false
	}
	for i, part := range parts {
		if i == len(parts)-1 && !folder || !IsArchiveName(part) {
			continue
		}
		prefix := strings.Join(parts[:i+1], "/")
		if _, err := Check(prefix); err != nil {
			return "", "", false
		}
		mode, err := describe(prefix)
		if err != nil {
			return "", "", false
		}
		if mode.IsRegular() {
			return prefix, strings.Join(parts[i+1:], "/"), true
		}
	}
	return "", "", false
}

func (t *Tree) split(rel string, folder bool) (archive, inner string, ok bool) {
	return splitArchive(rel, folder, func(prefix string) (fs.FileMode, error) {
		info, err := t.root.Stat(prefix)
		if err != nil {
			return 0, err
		}
		return info.Mode(), nil
	})
}

// InArchive reports whether rel lies in an archive. With folder it is meant as a folder, so an archive itself is one.
func (t *Tree) InArchive(rel string, folder bool) bool {
	_, _, ok := t.split(rel, folder)
	return ok
}

// Writable refuses folders that are an archive or lie in one, and entries that lie in one, all below the folder root.
// A root that cannot be opened is left to the change itself to report.
func Writable(root string, folders []string, entries ...string) error {
	t, err := Open(root)
	if err != nil {
		return nil
	}
	defer func() { _ = t.Close() }()
	for _, rel := range folders {
		if t.InArchive(rel, true) {
			return ErrInArchive
		}
	}
	for _, rel := range entries {
		if t.InArchive(rel, false) {
			return ErrInArchive
		}
	}
	return nil
}

// intoArchives is the way the kit reads archives through. It says of every path that goes through a file that there is
// nothing, which is what sends the kit into the archive.
type intoArchives struct{ fsys.FS }

func (b *intoArchives) missing(ctx context.Context, op fsys.Op, name string, itself bool, err error) error {
	if err == nil || errors.Is(err, fsys.ErrNotExist) {
		return err
	}
	at := name
	if !itself {
		at = path.Dir(at)
	}
	for ; at != "/" && at != "."; at = path.Dir(at) {
		info, failed := b.FS.Stat(ctx, at)
		if failed != nil {
			continue
		}
		if info.Mode.IsRegular() {
			return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrNotExist}
		}
		break
	}
	return err
}

// List implements fsys.FS.
func (b *intoArchives) List(ctx context.Context, name string) (fsys.Listing, error) {
	l, err := b.FS.List(ctx, name)
	return l, b.missing(ctx, fsys.OpList, name, true, err)
}

// Stat implements fsys.FS.
func (b *intoArchives) Stat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := b.FS.Stat(ctx, name)
	return info, b.missing(ctx, fsys.OpStat, name, false, err)
}

// Lstat implements fsys.FS.
func (b *intoArchives) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := b.FS.Lstat(ctx, name)
	return info, b.missing(ctx, fsys.OpLstat, name, false, err)
}

// ReadLink implements fsys.FS.
func (b *intoArchives) ReadLink(ctx context.Context, name string) (string, error) {
	target, err := b.FS.ReadLink(ctx, name)
	return target, b.missing(ctx, fsys.OpReadLink, name, false, err)
}

// Open implements fsys.FS.
func (b *intoArchives) Open(ctx context.Context, name string) (fsys.File, error) {
	f, err := b.FS.Open(ctx, name)
	if err == nil {
		f = archiveOpened(f)
	}
	return f, b.missing(ctx, fsys.OpOpen, name, false, err)
}

// archiveOpened lets a test watch what is read of an archive.
var archiveOpened = func(f fsys.File) fsys.File { return f }

// archiveFailed turns an error of reading an archive into one of this package.
func archiveFailed(err error) error {
	for _, k := range []struct{ is, says error }{
		{ErrArchiveLink, ErrArchiveLink},
		{archivefs.ErrEncrypted, ErrArchivePassword},
		{archivefs.ErrTooLarge, ErrArchiveTooLarge},
		{archivefs.ErrDamaged, ErrArchiveDamaged},
		{fsys.ErrChanged, ErrChanged},
		{fsys.ErrNotExist, fs.ErrNotExist},
		{fsys.ErrPermission, fs.ErrPermission},
		{archivefs.ErrUnsafe, ErrSpecial},
		{fsys.ErrUnsupported, ErrKind},
	} {
		if errors.Is(err, k.is) {
			return k.says
		}
	}
	return err
}
