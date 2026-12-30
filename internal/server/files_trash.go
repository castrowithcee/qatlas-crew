package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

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
	return c.changing(p.FilesAt, p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		if err := files.Writable(w.root, nil, p.Paths...); err != nil {
			return nil, err
		}
		w.goesOn(p.Undo)
		went, err := w.each(ctx, p.Paths, entries(w.root, false, p.Paths...),
			func(t *files.Tree) ([]files.Outcome, error) { return t.Trash(ctx, p.Paths), nil },
			func(f *files.ElevatedFolder, left []string) ([]files.Outcome, error) { return f.Trash(ctx, left), nil })
		if err != nil {
			return nil, w.g.refused(err, fileError)
		}
		out := api.FilesTrashed{Root: w.root, Entries: make([]api.EntryTrashed, len(went)), Undo: w.undoable()}
		for i, one := range went {
			e := api.EntryTrashed{Path: one.Path, Status: api.FileTrashed}
			if one.Err != nil {
				e.Status = api.FileFailed
				e.Reason, e.NoRights = w.g.left(one.Err, files.WhyKept)
			}
			if errors.Is(one.Err, files.ErrNoTrash) && !e.NoRights {
				e.Status, w.question = api.FileNoTrash, true
			}
			out.Entries[i] = e
		}
		return out, nil
	})
}

// binning runs fn for a request about the trash of the user, and with sudo about that of root too.
func (c *client) binning(sudo bool, fn func(ctx context.Context, w *fileChange) (any, error)) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) { return c.runChange(ctx, "", sudo, fn) })
}

func (c *client) trashList(p api.TrashList) (any, error) {
	return c.binning(p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		all, err := files.ListTrash(ctx)
		if err == nil && w.g != nil {
			var more []files.Trashed
			more, err = w.g.files.ListTrash(ctx)
			all = append(all, more...)
			slices.SortStableFunc(all, func(a, b files.Trashed) int { return b.Deleted.Compare(a.Deleted) })
		}
		if w.g.ended(err) {
			return nil, errSudoEnded
		}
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

// errRootTrash keeps an entry whose request does not ask for sudo.
var errRootTrash = because{errNoRights, "it is in the trash of root, which only sudo reaches"}

func (w *fileChange) trashOutcome(done string, err error) api.TrashOutcome {
	switch {
	case err == nil:
		return api.TrashOutcome{Status: done}
	case errors.Is(err, errNoRights):
		return api.TrashOutcome{Status: api.FileKept, Reason: err.Error(), NoRights: true}
	case w.g.ended(err):
		return api.TrashOutcome{Status: api.FileKept, Reason: errSudoEnded.text, NoRights: true}
	}
	return api.TrashOutcome{Status: api.FileKept, Reason: files.WhyKept(err)}
}

func (c *client) trashRestore(p api.TrashRestore) (any, error) {
	return c.binning(p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		var beside string
		var err error
		switch which := files.Shown(p.TrashEntryAt); {
		case !p.Root:
			beside, err = files.Restore(ctx, which)
		case w.g == nil:
			err = errRootTrash
		default:
			beside, err = w.g.files.Restore(ctx, which)
		}
		if errors.Is(err, files.ErrShared) {
			return nil, err
		}
		out := w.trashOutcome(api.FileRestored, err)
		out.Beside = beside
		return out, nil
	})
}

func (c *client) trashErase(p api.TrashErase) (any, error) {
	return c.binning(p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		var which [2][]files.Shown // of the user and of root
		var at [2][]int
		for i, e := range p.Entries {
			n := 0
			if e.Root {
				n = 1
			}
			which[n], at[n] = append(which[n], files.Shown(e)), append(at[n], i)
		}
		out := api.TrashErased{Entries: make([]api.TrashOutcome, len(p.Entries))}
		told := func(n int, errs []error) {
			for i, err := range errs {
				out.Entries[at[n][i]] = w.trashOutcome(api.FileGone, err)
			}
		}
		switch {
		case len(which[1]) == 0:
		case w.g == nil:
			told(1, slices.Repeat([]error{errRootTrash}, len(which[1])))
		default: // first, as it may ask before anything goes
			errs := w.g.files.Erase(ctx, which[1])
			if nothing, ok := errs[0].(*files.SharedError); ok {
				return nil, nothing
			}
			told(1, errs)
		}
		if len(which[0]) > 0 {
			told(0, files.Erase(ctx, which[0]))
		}
		return out, nil
	})
}
