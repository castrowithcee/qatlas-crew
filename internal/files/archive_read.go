package files

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/archivefs"
)

// archiveTime bounds one call that reads an archive.
const archiveTime = 2 * time.Minute

// maxArchived is the largest file in an archive that is read as text. Its content has to be unpacked at once.
const maxArchived = 1 << 20

// maxArchiveWays bounds the folders whose archives are remembered.
const maxArchiveWays = 4

// archiveWay keeps what has been read of the archives of one folder, which is costly to read again. Its folder is
// opened anew for each call.
type archiveWay struct {
	busy  chan struct{} // held by the call that uses it
	below *intoArchives
	files *archivefs.FS
	held  []*heldEntry // the latest used last
	idle  *time.Timer  // nil while nothing is held
}

var archiveWays struct {
	sync.Mutex
	all   map[string]*archiveWay
	order []string // the latest used last
}

func archiveWayOf(dir string) (*archiveWay, error) {
	archiveWays.Lock()
	defer archiveWays.Unlock()
	w := archiveWays.all[dir]
	if w == nil {
		w = &archiveWay{busy: make(chan struct{}, 1), below: &intoArchives{}}
		var err error
		if w.files, err = archivefs.New(w.below, archivefs.Options{}); err != nil {
			return nil, err
		}
		if archiveWays.all == nil {
			archiveWays.all = map[string]*archiveWay{}
		}
		archiveWays.all[dir] = w
	}
	archiveWays.order = append(slices.DeleteFunc(archiveWays.order, func(d string) bool { return d == dir }), dir)
	if len(archiveWays.order) > maxArchiveWays {
		delete(archiveWays.all, archiveWays.order[0])
		archiveWays.order = slices.Delete(archiveWays.order, 0, 1)
	}
	return w, nil
}

// withArchive runs fn with the way into the archive rel of the folder, which lies at the path at of that way. What
// fn opens it has to close.
func (t *Tree) withArchive(ctx context.Context, rel string, fn func(ctx context.Context, w *archiveWay, at string) error) error {
	ctx, cancel := context.WithTimeout(ctx, archiveTime)
	defer cancel()
	access, err := t.Access(ctx, false)
	if err != nil {
		return err
	}
	at, err := access.Path(rel)
	if err != nil {
		return err
	}
	w, err := archiveWayOf(t.dir)
	if err != nil {
		return err
	}
	select {
	case w.busy <- struct{}{}:
	case <-ctx.Done():
		return archiveFailed(ctx.Err())
	}
	defer func() { w.below.FS = nil; <-w.busy }()
	w.below.FS = access
	err = fn(ctx, w, at)
	// The kit says of a file that is no archive at all that there is nothing below it.
	if errors.Is(err, fsys.ErrNotExist) || errors.Is(err, fs.ErrNotExist) {
		switch kind, failed := w.files.Kind(ctx, at); {
		case failed != nil:
			return archiveFailed(failed)
		case kind == "":
			return ErrArchiveDamaged
		}
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) && err != nil {
		return ErrArchiveTooLarge // it takes longer than one call may
	}
	return archiveFailed(err)
}

// listArchive is List for the folder inner of the archive rel.
func (t *Tree) listArchive(rel, inner string) (entries []Entry, more bool, err error) {
	err = t.withArchive(context.Background(), rel, func(ctx context.Context, w *archiveWay, at string) error {
		files := w.files
		dir := path.Join(at, inner)
		listing, err := files.List(ctx, dir)
		if err != nil {
			return err
		}
		defer func() { _ = listing.Close() }()
		entries = []Entry{}
		for {
			part, err := listing.Next(ctx)
			for _, info := range part {
				if len(entries) == maxEntries {
					more = true
					return nil
				}
				entries = append(entries, archivedEntry(ctx, files, dir, info))
			}
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
		}
	})
	if err != nil {
		return nil, false, err
	}
	sortEntries(entries)
	return entries, more, nil
}

func archivedEntry(ctx context.Context, files fsys.FS, dir string, info fsys.Info) Entry {
	e := Entry{Name: info.Name, Kind: kindOf(info.Mode), Modified: info.ModTime, Hidden: strings.HasPrefix(info.Name, ".")}
	switch e.Kind {
	case KindFile:
		e.Size = info.Size
	case KindLink:
		e.Target = strings.ToValidUTF8(info.Link, "\uFFFD")
		led, err := files.Stat(ctx, path.Join(dir, info.Name))
		e.OpenDir = err == nil && led.Mode.IsDir()
	}
	if !utf8.ValidString(info.Name) {
		e.Name, e.Broken, e.OpenDir = strings.ToValidUTF8(info.Name, "\uFFFD"), true, false
	}
	return e
}

// readerAt reads an open entry.
type readerAt struct {
	ctx  context.Context
	file fsys.File
}

func (r readerAt) ReadAt(p []byte, off int64) (int, error) { return r.file.ReadAt(r.ctx, p, off) }

// readArchive is Read for the entry inner of the archive rel.
func (t *Tree) readArchive(rel, inner string) (out Content, err error) {
	err = t.withArchive(context.Background(), rel, func(ctx context.Context, w *archiveWay, at string) error {
		files := w.files
		f, err := files.Open(ctx, path.Join(at, inner))
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat(ctx)
		if err != nil {
			return err
		}
		revision := fmt.Sprintf("%d-%d", info.Size, info.ModTime.UnixNano())
		if info.Size > maxArchived {
			out = contentOf(nil, info.Size, info.ModTime, revision, whole)
			return nil
		}
		// Only the whole entry tells whether the archive has changed meanwhile.
		data, err := io.ReadAll(io.NewSectionReader(readerAt{ctx, f}, 0, maxArchived+1))
		if err != nil {
			return err
		}
		out = contentOf(append([]byte{}, data...), info.Size, info.ModTime, hashOf(data), whole)
		return nil
	})
	return out, err
}

// entryRevision changes with the archive and with the entry.
func (t *Tree) entryRevision(rel string, info fsys.Info) (string, error) {
	archive, err := t.root.Stat(rel)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%d-%d", sizeAndTime(archive), info.Size, info.ModTime.UnixNano()), nil
}

// readArchivePart is ReadPart for the entry inner of the archive rel.
func (t *Tree) readArchivePart(rel, inner, revision string, offset int64, size int) (data []byte, err error) {
	err = t.withArchive(context.Background(), rel, func(ctx context.Context, w *archiveWay, at string) error {
		files, name := w.files, path.Join(at, inner)
		info, err := files.Lstat(ctx, name)
		if errors.Is(err, fsys.ErrNotExist) || err == nil && !info.Mode.IsRegular() {
			return ErrChanged
		}
		if err != nil {
			return err
		}
		if now, err := t.entryRevision(rel, info); err != nil || now != revision || offset < 0 || offset+int64(size) > info.Size {
			return ErrChanged
		}
		if info.Size > heldAbove {
			archive, err := t.root.Stat(rel)
			if err != nil {
				return ErrChanged
			}
			key := rel + "/" + inner + "\x00" + revision
			if data, err = w.readHeld(ctx, key, name, archive, info.Size, offset, size); err != nil {
				return err
			}
			return fault("read")
		}
		f, err := files.Open(ctx, name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		data = make([]byte, size)
		if n, err := io.ReadFull(io.NewSectionReader(readerAt{ctx, f}, offset, int64(size)), data); n < size {
			return cmp.Or(notEnd(err), ErrChanged)
		}
		return fault("read")
	})
	return data, err
}

// tooLargeToCopy reports whether what paths name in archives is more than can be copied out at once.
func (t *Tree) tooLargeToCopy(ctx context.Context, paths []string) bool {
	var count TransferCount
	within := true
	for _, p := range paths {
		if rel, inner, ok := t.split(p, false); ok && within {
			_ = t.withArchive(ctx, rel, func(ctx context.Context, w *archiveWay, at string) error {
				within = count.size(ctx, unpacked{FS: w.files}, path.Join(at, inner))
				return nil
			})
		}
	}
	return !within
}

// walkArchive visits the entry w.top, which lies in the archive rel.
func (w *walk) walkArchive(rel string, skip []string, tooLarge bool) error {
	problem := func(err error) error {
		if len(skip) == 0 && !w.found(Walked{Index: w.index, Kind: KindOther, Problem: err}) {
			return errRefused
		}
		return nil
	}
	if tooLarge {
		return problem(ErrArchiveTooLarge)
	}
	err := w.t.withArchive(w.ctx, rel, func(ctx context.Context, kept *archiveWay, at string) error {
		files := kept.files
		full := func(p string) string { return at + strings.TrimPrefix(p, rel) }
		way := unpacked{FS: files, base: path.Dir(full(w.top))}
		if _, err := way.Lstat(ctx, full(w.top)); err != nil {
			return err
		}
		w.describe = func(p string) Walked { return w.t.describeArchived(ctx, way, rel, full(p)) }
		w.names = func(p string) ([]string, error) { return archivedNames(ctx, way, at, full(p)) }
		w.from = fromName
		return w.visit("", skip)
	})
	switch {
	case err == nil || errors.Is(err, errRefused):
		return err
	case w.ctx.Err() != nil:
		return w.ctx.Err()
	}
	return problem(err)
}

func (t *Tree) describeArchived(ctx context.Context, way unpacked, rel, name string) Walked {
	e := Walked{Kind: KindOther}
	info, err := way.Lstat(ctx, name)
	if err != nil {
		e.Problem = archiveFailed(err)
		return e
	}
	e.Modified, e.Mode = info.ModTime, info.Mode.Perm()
	switch kindOf(info.Mode) {
	case KindDir:
		e.Kind = KindDir
	case KindFile:
		if e.Revision, e.Problem = t.entryRevision(rel, info); e.Problem == nil {
			e.Kind, e.Size = KindFile, info.Size
		}
	case KindLink:
		target, err := way.ReadLink(ctx, name)
		if err != nil {
			e.Problem = archiveFailed(err)
		} else {
			e.Kind, e.Target = KindLink, target
		}
	default:
		e.Problem = ErrSpecial
	}
	return e
}

// archivedNames lists the folder dir of the archive at in the order in which its entries are read best: that of a
// packed tar archive is its own, so opening one after the other unpacks it only once.
func archivedNames(ctx context.Context, way unpacked, at, dir string) ([]string, error) {
	found, err := fsys.Entries(ctx, way, dir)
	if err != nil {
		return nil, archiveFailed(err)
	}
	names := slices.Sorted(maps.Keys(found))
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = path.Join(dir, name)
	}
	if ordered := way.Sequence(ctx, at, paths); ordered != nil {
		for i, p := range ordered {
			names[i] = path.Base(p)
		}
	}
	return names, nil
}

// fromName is what of names is left to visit from at on, all of them if it is gone.
func fromName(names []string, at string) []string {
	return names[max(slices.Index(names, at), 0):]
}
