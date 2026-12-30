package server

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

func init() {
	methods[api.MethodFilesTrash] = handle((*client).filesTrash)
	methods[api.MethodTrashList] = handle((*client).trashList)
	methods[api.MethodTrashRestore] = handle((*client).trashRestore)
	methods[api.MethodTrashErase] = handle((*client).trashErase)
}

func (c *client) filesTrash(p api.FilesTrash) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		tree, root, err := c.openFiles(p.FilesAt)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tree.Close() }()
		went := tree.Trash(ctx, p.Paths)
		out := api.FilesTrashed{Root: root, Entries: make([]api.EntryTrashed, len(went)), Undo: c.undoable(root, tree)}
		for i, w := range went {
			e := api.EntryTrashed{Path: w.Path, Status: api.FileTrashed}
			if w.Err != nil {
				e.Status, e.Reason = api.FileFailed, files.WhyKept(w.Err)
			}
			if errors.Is(w.Err, files.ErrNoTrash) {
				e.Status = api.FileNoTrash
			}
			out.Entries[i] = e
		}
		return out, nil
	})
}

func (c *client) trashList(p api.TrashList) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		all, err := files.ListTrash(ctx)
		if err != nil {
			return nil, invalid("the trash cannot be read: %s", files.WhyKept(err))
		}
		return trashPart(all, p.Offset), nil
	})
}

// trashPart puts as many entries from offset on into the answer as fit.
func trashPart(all []files.Trashed, offset int) api.Trash {
	out := api.Trash{Entries: []api.TrashEntry{}, Total: len(all)}
	size := 0
	for i := max(0, offset); i < len(all); i++ {
		e := all[i]
		wire := api.TrashEntry{TrashEntryAt: api.TrashEntryAt(e.Shown), Name: e.Name, Kind: string(e.Kind), Deleted: millis(e.Deleted)}
		b, _ := json.Marshal(wire)
		if size += len(b) + 1; size > maxFilePart {
			out.Next = i
			break
		}
		out.Entries = append(out.Entries, wire)
	}
	return out
}

func trashOutcome(done string, err error) api.TrashOutcome {
	if err != nil {
		return api.TrashOutcome{Status: api.FileKept, Reason: files.WhyKept(err)}
	}
	return api.TrashOutcome{Status: done}
}

func (c *client) trashRestore(p api.TrashEntryAt) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		beside, err := files.Restore(ctx, files.Shown(p))
		out := trashOutcome(api.FileRestored, err)
		out.Beside = beside
		return out, nil
	})
}

func (c *client) trashErase(p api.TrashErase) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		which := make([]files.Shown, len(p.Entries))
		for i, e := range p.Entries {
			which[i] = files.Shown(e)
		}
		out := api.TrashErased{Entries: make([]api.TrashOutcome, len(which))}
		for i, err := range files.Erase(ctx, which) {
			out.Entries[i] = trashOutcome(api.FileGone, err)
		}
		return out, nil
	})
}
