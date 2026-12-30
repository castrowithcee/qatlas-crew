package server

import (
	"context"
	"errors"
	"io/fs"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

func init() {
	methods[api.MethodFilesWrite] = handle((*client).filesWrite)
	methods[api.MethodFilesCreate] = handle((*client).filesCreate)
	methods[api.MethodFilesRename] = handle((*client).filesRename)
	methods[api.MethodFilesRenameMany] = handle((*client).filesRenameMany)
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
	return c.inTree(p.FilesAt, func(tree *files.Tree, root string) (any, error) {
		rev, err := tree.Create(p.Path, p.Folder)
		if err != nil {
			return nil, changeFailed(err)
		}
		return api.FileCreated{Root: root, Revision: rev, Undo: c.undoable(root, tree)}, nil
	})
}

func (c *client) filesRename(p api.FilesRename) (any, error) {
	return c.inTree(p.FilesAt, func(tree *files.Tree, root string) (any, error) {
		path, err := tree.Rename(p.Path, p.Name)
		if err != nil {
			return nil, changeFailed(err)
		}
		return api.FileRenamed{Root: root, Path: path, Undo: c.undoable(root, tree)}, nil
	})
}

func (c *client) filesRenameMany(p api.FilesRenameMany) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		tree, root, err := c.openFiles(p.FilesAt)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tree.Close() }()
		asked := make([]files.NewName, len(p.Entries))
		for i, e := range p.Entries {
			asked[i] = files.NewName(e)
		}
		named, err := tree.RenameMany(ctx, asked)
		var refused files.RefusedNames
		if errors.As(err, &refused) {
			return nil, invalid("%s", refused)
		}
		if err != nil {
			return nil, changeFailed(err)
		}
		out := api.FilesRenamed{Root: root, Entries: make([]api.EntryRenamed, len(named)), Undo: c.undoable(root, tree)}
		for i, n := range named {
			out.Entries[i] = api.EntryRenamed{Path: n.Path, Status: api.FileDoneRenaming, To: n.To}
			if n.Err != nil {
				out.Entries[i].Status, out.Entries[i].Reason = api.FileFailed, files.WhyKept(n.Err)
			}
		}
		return out, nil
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
	return c.inTree(p.FilesAt, func(tree *files.Tree, root string) (any, error) {
		out := api.FileRemoved{Root: root, Status: api.FileGone}
		switch err := tree.Remove(p.Path, p.All); {
		case errors.Is(err, files.ErrNotEmpty):
			out.Status = api.FileNotEmpty
		case err != nil:
			return nil, changeFailed(err)
		}
		return out, nil
	})
}

func (c *client) filesMove(p api.FilesMove) (any, error) {
	return c.inTree(p.FilesAt, func(tree *files.Tree, root string) (any, error) {
		moved, err := tree.Move(p.Paths, p.Into, p.Replace)
		if err != nil {
			return nil, changeFailed(err)
		}
		out := api.FilesMoved{Root: root, Entries: make([]api.EntryMoved, len(moved)), Undo: c.undoable(root, tree)}
		for i, m := range moved {
			e := api.EntryMoved{Path: m.Path, Status: api.FileMoved, To: m.To}
			switch {
			case errors.Is(m.Err, files.ErrExists):
				e.Status = api.FileExists
			case errors.Is(m.Err, files.ErrApart) && !errors.Is(m.Err, files.ErrAside):
				e.Status, e.Reason = api.FileApart, entryReason(m.Err)
			case errors.Is(m.Err, files.ErrLeft):
				e.Reason = m.Err.Error()
			case m.Err != nil:
				e.Status, e.Reason = api.FileFailed, entryReason(m.Err)
			}
			out.Entries[i] = e
		}
		return out, nil
	})
}

func (c *client) filesRemoveMany(p api.FilesRemoveMany) (any, error) {
	return c.inTree(p.FilesAt, func(tree *files.Tree, root string) (any, error) {
		removed := tree.RemoveMany(p.Paths, p.All)
		out := api.FilesRemoved{Root: root, Entries: make([]api.EntryRemoved, len(removed))}
		for i, r := range removed {
			e := api.EntryRemoved{Path: r.Path, Status: api.FileGone}
			switch {
			case errors.Is(r.Err, files.ErrNotEmpty):
				e.Status = api.FileNotEmpty
			case r.Err != nil:
				e.Status, e.Reason = api.FileFailed, entryReason(r.Err)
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
		files.ErrOutside, files.ErrKind, files.ErrApart,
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
