package server

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() { methods[api.MethodFilesUndo] = handle((*client).filesUndo) }

// maxUndo bounds how many changes a connection can take back.
const maxUndo = 100

// fileUndo holds the changes a connection can take back. They end with it, so that nobody takes back what another
// client has done.
type fileUndo struct {
	mu   sync.Mutex
	kept []undoable // the oldest first
}

type undoable struct {
	id, root string
	change   *files.Change
}

func (f *fileUndo) keep(u undoable) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kept = append(f.kept, u)
	if len(f.kept) > maxUndo {
		f.kept = slices.Delete(f.kept, 0, 1)
	}
}

// take hands a change to one request alone, which keeps it again if something of it is left.
func (f *fileUndo) take(id string) (undoable, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.kept, func(u undoable) bool { return u.id == id })
	if i < 0 {
		return undoable{}, false
	}
	u := f.kept[i]
	f.kept = slices.Delete(f.kept, i, i+1)
	return u, true
}

// keepUndo keeps change under the name id for files.undo and returns that, "" if there is nothing to take back.
func (c *client) keepUndo(id, root string, change *files.Change) string {
	if change == nil || !c.conn.Agreed().Has(proto.CapFilesUndo) {
		return ""
	}
	c.undo.keep(undoable{id: id, root: root, change: change})
	return id
}

func (c *client) filesUndo(p api.FilesUndo) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		u, ok := c.undo.take(p.Undo)
		if !ok {
			return nil, fmt.Errorf("%w: this change can no longer be undone", state.ErrNotFound)
		}
		defer func() {
			if !u.change.Done() {
				c.undo.keep(u)
			}
		}()
		elevated := u.change.Elevated()
		switch {
		case elevated && !p.Sudo:
			return nil, because{errNoRights, "this was done with sudo, which it takes to undo it"}
		case p.Sudo && !elevated:
			defer c.spendSudo()
		}
		return c.runChange(ctx, u.root, elevated, func(ctx context.Context, w *fileChange) (any, error) {
			undone, err := w.undo(ctx, u.change, p.Delete)
			if errors.Is(err, files.ErrShared) {
				return nil, err
			}
			if err != nil {
				return nil, fileError(err)
			}
			out := api.FilesUndone{Root: u.root, Entries: make([]api.EntryUndone, len(undone))}
			for i, e := range undone {
				out.Entries[i] = w.undoneEntry(e)
				if e.Err != nil && files.Writable(u.root, nil, e.Path, e.To) != nil {
					out.Entries[i].Reason = files.ErrInArchive.Error()
				}
			}
			return out, nil
		})
	})
}

func (w *fileChange) undo(ctx context.Context, change *files.Change, remove bool) (undone []files.Undone, err error) {
	if w.g != nil {
		if err := w.g.files.GuardUndo(ctx, w.root, change, remove); err != nil {
			return nil, err
		}
		return w.g.files.Undo(ctx, w.root, change, remove), nil
	}
	tree, err := files.Open(w.root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tree.Close() }()
	return tree.Undo(ctx, change, remove), nil
}

func (w *fileChange) undoneEntry(e files.Undone) api.EntryUndone {
	out := api.EntryUndone{Path: e.Path, Status: api.FileUndone, To: e.To, Replaced: e.Replaced}
	switch {
	case errors.Is(e.Err, files.ErrNoTrash):
		out.Status, out.Reason, w.question = api.FileNoTrash, files.WhyKept(e.Err), true
	case e.Err != nil:
		out.Status, out.Reason = api.FileKept, files.WhyKept(e.Err)
		if w.g.ended(e.Err) {
			out.Reason, out.NoRights = errSudoEnded.text, true
		}
	}
	return out
}
