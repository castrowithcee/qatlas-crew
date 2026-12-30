package files

import (
	"context"
	"errors"
	"path"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// bins is the way to the trash of root alone.
func (e *Elevated) bins(ctx context.Context) (*ElevatedAccess, error) {
	bin, err := e.rootTrash(ctx)
	return &ElevatedAccess{files: e.files, tree: elevatedTree{client: e.client}, bin: bin, turn: &e.turn, shared: e.shared}, err
}

// ListTrash returns what the trash of root holds, the newest first.
func (e *Elevated) ListTrash(ctx context.Context) ([]Trashed, error) {
	way, err := e.bins(ctx)
	if err != nil {
		return nil, elevatedError(err)
	}
	items, err := fileops.Trashed(ctx, way, true)
	if err != nil {
		return nil, elevatedError(err)
	}
	return trashed(items), nil
}

// Restore is the function Restore for the trash of root.
func (e *Elevated) Restore(ctx context.Context, s Shown) (beside string, err error) {
	all, err := e.ListTrash(ctx)
	if err != nil {
		return "", err
	}
	item, err := find(all, s)
	if err != nil {
		return "", err
	}
	if item.From == "" {
		return "", ErrNoOrigin
	}
	writes.Lock()
	defer writes.Unlock()
	ctx, stop := context.WithTimeout(ctx, undoTime)
	defer stop()
	dir := path.Dir(item.From)
	way, err := e.Access(ctx, dir, true)
	switch {
	case errors.Is(err, ErrKind):
		return "", ErrNoFolder
	case err != nil:
		return "", undoError(err, false)
	case way.top() != dir:
		return "", ErrLink
	}
	if err = e.Guard(ctx, Way{Path: item.From}); err != nil {
		return "", err
	}
	if err = restore(ctx, way, item); !errors.Is(err, ErrTaken) || item.State.Mode.IsDir() {
		return "", err
	}
	if item.From, err = freeBeside(ctx, way, item.From); err == nil {
		err = restore(ctx, way, item)
	}
	if err != nil {
		return "", err
	}
	return shownText(fsys.Native("", item.From)), nil
}

// freeBeside is a free path beside the file at, or ErrTaken for a folder.
func freeBeside(ctx context.Context, files fsys.FS, at string) (string, error) {
	there, err := files.Lstat(ctx, at)
	if err != nil {
		return "", undoError(err, false)
	}
	for n := 2; n < maxNumbers && !there.Mode.IsDir(); n++ {
		try := path.Join(path.Dir(at), numbered(path.Base(at), n, false))
		_, err := files.Lstat(ctx, try)
		if errors.Is(err, fsys.ErrNotExist) {
			return try, nil
		}
		if err != nil {
			return "", undoError(err, false)
		}
	}
	return "", ErrTaken
}

// Erase is the function Erase for the trash of root. With a SharedError it has deleted nothing.
func (e *Elevated) Erase(ctx context.Context, which []Shown) []error {
	out := make([]error, len(which))
	all, err := e.ListTrash(ctx)
	var way *ElevatedAccess
	if err == nil {
		way, err = e.bins(ctx)
	}
	if err == nil {
		err = e.guardErase(ctx, all, which)
	}
	for i, s := range which {
		var item trash.Item
		switch out[i] = err; {
		case err != nil:
			continue
		case ctx.Err() != nil:
			out[i] = ErrUnfinished
			continue
		}
		if item, out[i] = find(all, s); out[i] == nil {
			out[i] = way.erasing(ctx, func(e *erasing) error { return eraseWith(ctx, e, item) })
		}
	}
	return out
}

func (e *Elevated) guardErase(ctx context.Context, all []Trashed, which []Shown) error {
	var ways []Way
	for _, s := range which {
		if item, err := find(all, s); err == nil {
			ways = append(ways, Way{Path: item.Path, Deep: true})
		}
	}
	return e.Guard(ctx, ways...)
}
