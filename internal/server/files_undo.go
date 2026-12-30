package server

import (
	"context"
	"crypto/rand"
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

// undoable keeps what tree has just changed and returns its name for files.undo, "" if there is nothing to take back.
func (c *client) undoable(root string, tree *files.Tree) string {
	return c.keepUndo(rand.Text(), root, tree.Change()) // never the name of another connection
}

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
		tree, err := files.Open(u.root)
		if err != nil {
			return nil, fileError(err)
		}
		defer func() { _ = tree.Close() }()
		undone := tree.Undo(ctx, u.change, p.Delete)
		out := api.FilesUndone{Root: u.root, Entries: make([]api.EntryUndone, len(undone))}
		for i, e := range undone {
			out.Entries[i] = api.EntryUndone{Path: e.Path, Status: api.FileUndone, To: e.To, Replaced: e.Replaced}
			if e.Err != nil {
				out.Entries[i].Status, out.Entries[i].Reason = api.FileKept, files.WhyKept(e.Err)
			}
			if errors.Is(e.Err, files.ErrNoTrash) {
				out.Entries[i].Status = api.FileNoTrash
			}
		}
		return out, nil
	})
}
