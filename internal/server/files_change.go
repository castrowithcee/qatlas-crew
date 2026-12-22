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
	methods[api.MethodFilesCount] = handle((*client).filesCount)
	methods[api.MethodFilesRemove] = handle((*client).filesRemove)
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
		files.ErrExists, files.ErrName, files.ErrNotEmpty, files.ErrRoot,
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

func (c *client) filesWrite(p api.FilesWrite) (any, error) {
	return c.inTree(p.FilesAt, func(tree *files.Tree, root string) (any, error) {
		saved, err := tree.Save(p.Path, files.Edit{Text: p.Text, Encoding: p.Encoding, EOL: p.EOL, Revision: p.Revision})
		if err != nil {
			return nil, changeFailed(err)
		}
		out := api.FileWritten{Root: root, Status: api.FileSaved, Revision: saved.Revision}
		if saved.Changed {
			out.Status = api.FileChanged
		} else if err := c.s.dropDraft(root, p.Path); err != nil {
			c.s.log.Warn("a draft could not be removed", "err", cause(err))
		}
		return out, nil
	})
}

func (c *client) filesCreate(p api.FilesCreate) (any, error) {
	return c.inTree(p.FilesAt, func(tree *files.Tree, root string) (any, error) {
		rev, err := tree.Create(p.Path, p.Folder)
		if err != nil {
			return nil, changeFailed(err)
		}
		return api.FileCreated{Root: root, Revision: rev}, nil
	})
}

func (c *client) filesRename(p api.FilesRename) (any, error) {
	return c.inTree(p.FilesAt, func(tree *files.Tree, root string) (any, error) {
		path, err := tree.Rename(p.Path, p.Name)
		if err != nil {
			return nil, changeFailed(err)
		}
		return api.FileRenamed{Root: root, Path: path}, nil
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
