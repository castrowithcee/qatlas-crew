package files

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// rel is name below the open folder.
func (a *Access) rel(name string) string {
	return strings.TrimPrefix(strings.TrimPrefix(name, strings.TrimSuffix(a.root, "/")), "/")
}

// below is the path of name, which lies in the folder at, for one who knows that folder as dir.
func (a *Access) below(dir, at, name string) string {
	return path.Join(dir, strings.TrimPrefix(strings.TrimPrefix(name, at), "/"))
}

// way is how the kit reaches the entry it and the folder it goes to.
func (t *Transfer) way(it *transferItem) fsys.FS {
	switch {
	case t.order.Move:
		return newMover(t.target, it.at, t.into, it.apart)
	case t.source != t.target:
		return &between{Access: t.target, from: t.source, src: it.at, into: t.into}
	}
	return t.target
}

// between copies the entry src from the folder of from into the folder into of the embedded Access. Everything that
// changes something is for the latter alone.
type between struct {
	*Access
	from      *Access
	src, into string
}

func (b *between) side(name string) *Access {
	switch {
	case under(name, b.src) && (!under(name, b.into) || len(b.into) < len(b.src)):
		return b.from
	case under(name, b.root) || under(b.root, name):
		return b.Access
	}
	return b.from
}

// List implements fsys.FS.
func (b *between) List(ctx context.Context, name string) (fsys.Listing, error) {
	return b.side(name).List(ctx, name)
}

// Stat implements fsys.FS.
func (b *between) Stat(ctx context.Context, name string) (fsys.Info, error) {
	return b.side(name).Stat(ctx, name)
}

// Lstat implements fsys.FS.
func (b *between) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	return b.side(name).Lstat(ctx, name)
}

// ReadLink implements fsys.FS.
func (b *between) ReadLink(ctx context.Context, name string) (string, error) {
	return b.side(name).ReadLink(ctx, name)
}

// Open implements fsys.FS.
func (b *between) Open(ctx context.Context, name string) (fsys.File, error) {
	return b.side(name).Open(ctx, name)
}

// mover moves the entry src into the folder dir. Where the kit has to copy, it adds what the kit leaves out: a new
// entry gets the access list and attributes of its original, and no original goes before its copy is on the disk.
type mover struct {
	*Access
	src, dir string
	// again are folders the kit makes again, which have no original.
	again map[string]bool
	// apart are entries that cannot move as they are, also those an earlier run has found. Its copy may have the new name.
	apart map[string]bool

	mu     sync.Mutex
	made   map[string]bool // new folders
	filled map[string]bool // folders with something new, below the open one
	synced map[string]error
}

func newMover(a *Access, src, dir string, apart map[string]bool) *mover {
	return &mover{Access: a, src: src, dir: dir, apart: apart, again: map[string]bool{}, made: map[string]bool{},
		filled: map[string]bool{}, synced: map[string]error{}}
}

func (m *mover) note(name string, folder bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.made[name] = folder
	m.filled[path.Dir(m.rel(name))] = true
}

// hand gives the copy at, which becomes to, what the original has besides its content.
func (m *mover) hand(at, to string) error {
	from := m.rel(m.src + strings.TrimPrefix(to, entryBelow(m.dir, to)))
	info, err := m.tree.root.Lstat(from)
	if err != nil || !info.IsDir() && !info.Mode().IsRegular() {
		return err
	}
	return m.tree.handRights(m.tree, from, m.rel(at), info)
}

// named calls rename, for a finished copy after hand.
func (m *mover) named(from, to string, rename func() error) error {
	whole := path.Dir(from) != path.Dir(to)
	if whole && m.apart[from] {
		return refusal(fsys.OpRename, from, otherDevice)
	}
	if !whole {
		if err := m.hand(from, to); err != nil {
			return refusal(fsys.OpRename, to, err)
		}
	}
	err := rename()
	switch {
	case err == nil:
		m.note(to, false)
	case whole && errors.Is(err, fsys.ErrUnsupported): // the kit tries one after the other
		m.apart[from] = true
	}
	return err
}

// Rename implements fsys.FS.
func (m *mover) Rename(ctx context.Context, from, to string) error {
	return m.named(from, to, func() error { return m.Access.Rename(ctx, from, to) })
}

// RenameOver implements fsys.FS.
func (m *mover) RenameOver(ctx context.Context, from, to string) error {
	return m.named(from, to, func() error { return m.Access.RenameOver(ctx, from, to) })
}

// Mkdir implements fsys.FS.
func (m *mover) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	err := m.Access.Mkdir(ctx, name, perm)
	if err == nil {
		m.note(name, !m.again[name])
	}
	return err
}

// SetModTime implements fsys.FS. It is the last the kit does with a new folder.
func (m *mover) SetModTime(ctx context.Context, name string, when time.Time) error {
	m.mu.Lock()
	folder := m.made[name]
	m.mu.Unlock()
	if folder {
		if err := m.hand(name, name); err != nil {
			return refusal(fsys.OpSetModTime, name, err)
		}
	}
	return m.Access.SetModTime(ctx, name, when)
}

// Remove implements fsys.FS.
func (m *mover) Remove(ctx context.Context, name string) error {
	if under(name, m.src) {
		if err := m.sync(); err != nil {
			return refusal(fsys.OpRemove, name, err)
		}
	}
	return m.Access.Remove(ctx, name)
}

// sync writes the folders with something new to the disk, each once.
func (m *mover) sync() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for dir := range m.filled {
		if err := m.tree.keep(dir, m.synced); err != nil {
			return err
		}
	}
	return nil
}
