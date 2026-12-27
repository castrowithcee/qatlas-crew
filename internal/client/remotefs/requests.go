package remotefs

import (
	"context"
	"errors"
	"io/fs"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// kind is that of the entry part in the folder dir, which has no link on its way. files.transfer.check says it
// without looking below a folder, unlike files.transfer.list.
func (f *FS) kind(ctx context.Context, dir, part string) (string, error) {
	if !named(part) {
		return "", fs.ErrNotExist
	}
	got, err := f.check(ctx, dir, []string{part})
	if err == nil && got[0].Kind != "" {
		return got[0].Kind, nil
	}
	var peer *proto.Error
	if err != nil && !errors.As(err, &peer) {
		return "", err
	}
	// The server does not say whether there is nothing or it may not look. Listing what is not there says why.
	rel := part
	if dir != "" {
		rel = dir + "/" + part
	}
	e, listErr := f.entry(ctx, rel)
	switch {
	case listErr != nil:
		return "", listErr
	case e.Reason != "":
		return "", refused(e.Reason)
	}
	return "", fs.ErrNotExist
}

// rootThere fails if the folder itself cannot be opened.
func (f *FS) rootThere(ctx context.Context) error {
	_, err := f.check(ctx, "", []string{})
	return err
}

func (f *FS) check(ctx context.Context, dir string, names []string) ([]api.TransferName, error) {
	out, err := ask(f, ctx, func(ctx context.Context, s transfer.Side) (api.TransferNames, error) {
		return s.Check(ctx, api.TransferCheck{FilesAt: api.FilesAt{Root: f.root, Path: dir}, Names: names})
	})
	if err != nil {
		return nil, known(err)
	}
	if len(out.Names) != len(names) {
		return nil, errAnswer
	}
	return out.Names, nil
}

// known adds what an error of a server means to it.
func known(err error) error {
	var peer *proto.Error
	if errors.As(err, &peer) && peer.Code == api.CodeNotFound {
		return errors.Join(fs.ErrNotExist, err)
	}
	return err
}

func (f *FS) list(ctx context.Context, paths []string, cursor []byte) (api.TransferListed, error) {
	out, err := ask(f, ctx, func(ctx context.Context, s transfer.Side) (api.TransferListed, error) {
		return s.List(ctx, api.TransferList{FilesAt: api.FilesAt{Root: f.root}, Paths: paths, Cursor: cursor})
	})
	return out, known(err)
}

// entry describes rel itself. It must not be a folder.
func (f *FS) entry(ctx context.Context, rel string) (api.TransferEntry, error) {
	out, err := f.list(ctx, []string{rel}, nil)
	switch {
	case err != nil:
		return api.TransferEntry{}, err
	case len(out.Entries) == 0 || out.Entries[0].Index != 0 || out.Entries[0].Path != "":
		return api.TransferEntry{}, errAnswer
	}
	return out.Entries[0], nil
}

// read reads size bytes from offset on of the file rel with this revision.
func (f *FS) read(rel, revision string, offset int64, size int) ([]byte, error) {
	out, err := ask(f, f.ctx, func(ctx context.Context, s transfer.Side) (api.TransferContents, error) {
		return s.Read(ctx, api.TransferRead{FilesAt: api.FilesAt{Root: f.root},
			Parts: []api.TransferWanted{{Path: rel, Revision: revision, Offset: offset, Size: size}}})
	})
	if err != nil {
		return nil, known(err)
	}
	if len(out.Parts) != 1 {
		return nil, errAnswer
	}
	switch p := out.Parts[0]; {
	case p.Status == api.TransferChanged:
		return nil, ErrChanged
	case p.Status != api.TransferDone:
		return nil, refused(p.Reason)
	case p.Zeros && len(p.Data) == 0:
		return make([]byte, size), nil
	case !p.Zeros && len(p.Data) == size:
		return p.Data, nil
	}
	return nil, errAnswer
}
