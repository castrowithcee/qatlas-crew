package server

import (
	"context"
	"errors"
	"io/fs"
	"path"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

func init() {
	methods[api.MethodFilesWrite] = handle((*client).filesWrite)
	methods[api.MethodFilesCreate] = handle((*client).filesCreate)
	methods[api.MethodFilesRename] = handle((*client).filesRename)
	methods[api.MethodFilesCount] = handle((*client).filesCount)
	methods[api.MethodFilesRemove] = handle((*client).filesRemove)
	methods[api.MethodFilesMove] = handle((*client).filesMove)
	methods[api.MethodFilesRemoveMany] = handle((*client).filesRemoveMany)
}

// atRoot runs fn with the root of a request, from a goroutine of its own.
func (c *client) atRoot(at api.FilesAt, fn func(root string) (any, error)) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(context.Context) (any, error) {
		root, err := c.fileRoot(at)
		if err != nil {
			return nil, err
		}
		return fn(root)
	})
}

// inTree runs fn with the opened root of a request, from a goroutine of its own.
func (c *client) inTree(at api.FilesAt, fn func(tree *files.Tree, root string) (any, error)) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(context.Context) (any, error) {
		tree, root, err := c.openFiles(at)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tree.Close() }()
		return fn(tree, root)
	})
}

// changeFailed is fileError for a change.
func changeFailed(err error) error {
	for _, known := range files.ArchiveErrors {
		if errors.Is(err, known) {
			return known // which has a code of its own
		}
	}
	for _, known := range []error{
		files.ErrReadOnly, files.ErrRights, files.ErrHardLinked, files.ErrText, files.ErrTooLarge,
		files.ErrExists, files.ErrName, files.ErrNotEmpty, files.ErrRoot, files.ErrApart,
	} {
		if errors.Is(err, known) {
			return invalid("%v", known)
		}
	}
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, files.ErrOutside) || errors.Is(err, files.ErrKind) {
		return fileError(err)
	}
	return invalid("cannot change the file or folder")
}

func (c *client) filesCreate(p api.FilesCreate) (any, error) {
	return c.changing(p.FilesAt, p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		if err := files.Writable(w.root, nil, p.Path); err != nil {
			return nil, err
		}
		var rev string
		err := w.one(ctx, entries(w.root, false, p.Path), func(t *files.Tree) (err error) { rev, err = t.Create(p.Path, p.Folder); return err },
			func(f *files.ElevatedFolder) (err error) { rev, err = f.Create(ctx, p.Path, p.Folder); return err })
		if err != nil {
			return nil, w.g.refused(err, changeFailed)
		}
		return api.FileCreated{Root: w.root, Revision: rev, Undo: w.undoable()}, nil
	})
}

func (c *client) filesRename(p api.FilesRename) (any, error) {
	return c.changing(p.FilesAt, p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		if err := files.Writable(w.root, nil, p.Path); err != nil {
			return nil, err
		}
		var path string
		err := w.one(ctx, entries(w.root, false, p.Path), func(t *files.Tree) (err error) { path, err = t.Rename(p.Path, p.Name); return err },
			func(f *files.ElevatedFolder) (err error) { path, err = f.Rename(ctx, p.Path, p.Name); return err })
		if err != nil {
			return nil, w.g.refused(err, changeFailed)
		}
		return api.FileRenamed{Root: w.root, Path: path, Undo: w.undoable()}, nil
	})
}

func (c *client) filesCount(p api.FilesAt) (any, error) {
	return c.inTree(p, func(tree *files.Tree, root string) (any, error) {
		in, err := tree.Count(p.Path)
		if err != nil {
			return nil, changeFailed(err)
		}
		return api.FileCount{Root: root, Files: in.Files, Folders: in.Folders, More: in.More}, nil
	})
}

func (c *client) filesRemove(p api.FilesRemove) (any, error) {
	return c.changing(p.FilesAt, p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		if err := files.Writable(w.root, nil, p.Path); err != nil {
			return nil, err
		}
		out := api.FileRemoved{Root: w.root, Status: api.FileGone}
		removed, err := w.each(ctx, []string{p.Path}, entries(w.root, p.All, p.Path),
			func(t *files.Tree) ([]files.Outcome, error) {
				return []files.Outcome{{Err: t.Remove(p.Path, p.All)}}, nil
			},
			func(f *files.ElevatedFolder, left []string) ([]files.Outcome, error) {
				return f.RemoveMany(ctx, left, p.All), nil
			})
		if err == nil {
			err = removed[0].Err
		}
		switch {
		case errors.Is(err, files.ErrNotEmpty):
			out.Status, w.question = api.FileNotEmpty, true
		case err != nil:
			return nil, w.g.refused(err, changeFailed)
		}
		return out, nil
	})
}

func (c *client) filesMove(p api.FilesMove) (any, error) {
	return c.changing(p.FilesAt, p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		if err := files.Writable(w.root, []string{p.Into}, p.Paths...); err != nil {
			return nil, err
		}
		w.goesOn(p.Undo)
		moved, err := w.each(ctx, p.Paths, moveWays(w.root, p),
			func(t *files.Tree) ([]files.Outcome, error) { return t.Move(p.Paths, p.Into, p.Replace) },
			func(f *files.ElevatedFolder, left []string) ([]files.Outcome, error) {
				return f.Move(ctx, left, p.Into, p.Replace, w.done)
			})
		if err != nil {
			return nil, w.g.refused(err, changeFailed)
		}
		out := api.FilesMoved{Root: w.root, Entries: make([]api.EntryMoved, len(moved)), Undo: w.undoable()}
		for i, m := range moved {
			out.Entries[i] = w.movedEntry(m)
		}
		return out, nil
	})
}

func moveWays(root string, p api.FilesMove) []files.Way {
	ways := entries(root, false, p.Paths...)
	for _, into := range entries(root, false, p.Into) {
		into.Follow = true
		ways = append(ways, into)
	}
	if p.Replace {
		for _, one := range p.Paths { // what it replaces goes with all it holds
			ways = append(ways, entries(root, true, path.Join(p.Into, path.Base(one)))...)
		}
	}
	return ways
}

func (w *fileChange) movedEntry(m files.Outcome) api.EntryMoved {
	e := api.EntryMoved{Path: m.Path, Status: api.FileMoved, To: m.To}
	switch {
	case errors.Is(m.Err, files.ErrExists):
		e.Status, w.question = api.FileExists, true
	case errors.Is(m.Err, files.ErrApart) && !errors.Is(m.Err, files.ErrAside):
		e.Status, e.Reason, w.question = api.FileApart, entryReason(m.Err), true
	case errors.Is(m.Err, files.ErrLeft):
		e.Reason = m.Err.Error()
	case m.Err != nil:
		e.Status = api.FileFailed
		e.Reason, e.NoRights = w.g.left(m.Err, entryReason)
	}
	return e
}

func (c *client) filesRemoveMany(p api.FilesRemoveMany) (any, error) {
	return c.changing(p.FilesAt, p.Sudo, func(ctx context.Context, w *fileChange) (any, error) {
		if err := files.Writable(w.root, nil, p.Paths...); err != nil {
			return nil, err
		}
		removed, err := w.each(ctx, p.Paths, entries(w.root, p.All, p.Paths...),
			func(t *files.Tree) ([]files.Outcome, error) { return t.RemoveMany(p.Paths, p.All), nil },
			func(f *files.ElevatedFolder, left []string) ([]files.Outcome, error) {
				return f.RemoveMany(ctx, left, p.All), nil
			})
		if err != nil {
			return nil, w.g.refused(err, changeFailed)
		}
		out := api.FilesRemoved{Root: w.root, Entries: make([]api.EntryRemoved, len(removed))}
		for i, r := range removed {
			e := api.EntryRemoved{Path: r.Path, Status: api.FileGone}
			switch {
			case errors.Is(r.Err, files.ErrNotEmpty):
				e.Status, w.question = api.FileNotEmpty, true
			case r.Err != nil:
				e.Status = api.FileFailed
				e.Reason, e.NoRights = w.g.left(r.Err, entryReason)
			}
			out.Entries[i] = e
		}
		return out, nil
	})
}

// entryReason says in the words of changeFailed why one entry of several failed.
func entryReason(err error) string {
	if errors.Is(err, files.ErrAside) {
		return err.Error() // names the entry that is left
	}
	for _, known := range []error{
		files.ErrReadOnly, files.ErrName, files.ErrRoot, files.ErrInside, files.ErrHolds, files.ErrTwice,
		files.ErrOutside, files.ErrKind, files.ErrApart, files.ErrUnfinished, files.ErrShared,
	} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return "no such file or folder"
	}
	return "cannot change the file or folder"
}
