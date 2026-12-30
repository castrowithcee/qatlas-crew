package server

import (
	"context"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

func init() { methods[api.MethodFilesRenameMany] = handle((*client).filesRenameMany) }

func (c *client) filesRenameMany(p api.FilesRenameMany) (any, error) {
	return c.changing(p.FilesAt, p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		paths := make([]string, len(p.Entries))
		for i, e := range p.Entries {
			paths[i] = e.Path
		}
		if err := files.Writable(w.root, nil, paths...); err != nil {
			return nil, err
		}
		w.goesOn(p.Undo)
		named, err := w.rename(ctx, p.Entries)
		if err != nil {
			return nil, w.g.refused(err, namesRefused)
		}
		lacks := slices.ContainsFunc(named, func(n files.Named) bool { _, lacks := w.g.left(n.Err, files.WhyKept); return n.Err != nil && lacks })
		out := api.FilesRenamed{Root: w.root, Entries: make([]api.EntryRenamed, len(named)), Undo: w.undoable()}
		for i, n := range named {
			out.Entries[i] = api.EntryRenamed{Path: n.Path, Status: api.FileDoneRenaming, To: n.To}
			if n.Err != nil {
				reason, _ := w.g.left(n.Err, nameReason)
				// Names that are swapped depend on each other, so what is left goes on together.
				out.Entries[i].Status, out.Entries[i].Reason, out.Entries[i].NoRights = api.FileFailed, reason, lacks
			}
		}
		return out, nil
	})
}

// rename gives the names, and with sudo those too that are left for want of rights. An error means that nothing has
// another name.
func (w *fileChange) rename(ctx context.Context, asked []api.EntryName) (named []files.Named, err error) {
	names := make([]files.NewName, len(asked))
	var ways []files.Way
	for i, e := range asked {
		names[i] = files.NewName(e)
		ways = append(ways, entries(w.root, false, e.Path)...)
	}
	if err := w.guard(ctx, ways...); err != nil {
		return nil, err
	}
	begun := w.tree(func(t *files.Tree) (err error) { named, err = t.RenameMany(ctx, names); return err })
	lacks := lacking(begun) || slices.ContainsFunc(named, func(n files.Named) bool { return lacking(n.Err) })
	if w.g == nil || !lacks {
		return named, begun
	}
	if begun != nil {
		named = make([]files.Named, len(names))
		for i, n := range names {
			named[i] = files.Named{Path: n.Path, To: n.Path, Err: begun}
		}
	}
	var left []int
	var which []files.NewName
	for i, n := range named {
		if n.Err != nil {
			left, which = append(left, i), append(which, files.NewName{Path: n.To, Name: names[i].Name})
		}
	}
	var again []files.Named
	err = w.folder(ctx, func(f *files.ElevatedFolder) (err error) { again, err = f.RenameMany(ctx, which); return err })
	if err != nil && begun != nil {
		return nil, err
	}
	for n, i := range left {
		if named[i].Err = err; err == nil {
			named[i].To, named[i].Err = again[n].To, again[n].Err
		}
	}
	return named, nil
}

// namesRefused is changeFailed for names, which says which one cannot be given.
func namesRefused(err error) error {
	var refused files.RefusedNames
	if errors.As(err, &refused) {
		return invalid("%s", refused)
	}
	return changeFailed(err)
}

func nameReason(err error) string {
	var refused files.RefusedNames
	if errors.As(err, &refused) {
		return refused.Error()
	}
	return files.WhyKept(err)
}
