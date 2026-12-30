package exchange

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

// Finish removes the originals of entries that were copied into a folder.
func (f *Files) Finish(ctx context.Context, p api.TransferFinish) (out api.TransferOutcomes, err error) {
	if len(p.Entries) > api.MaxTransferEntries {
		return out, invalid("at most %d entries", api.MaxTransferEntries)
	}
	folder, _, err := f.folder(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = folder.Close() }()
	tree, _, err := f.Open(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = tree.Close() }()
	all := make([]files.Handed, len(p.Entries))
	for i, e := range p.Entries {
		all[i] = files.Handed{Path: e.Path, To: e.To, Kind: files.Kind(e.Kind), Revision: e.Revision, Target: e.Target,
			Made: e.Made}
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	for i, err := range tree.HandOver(folder, all) {
		if tree.InArchive(all[i].Path, false) {
			err = files.ErrInArchive // nothing moves out of an archive
		}
		o := outcome(err)
		if errors.Is(err, files.ErrStale) || errors.Is(err, files.ErrNoCopy) {
			o.Status = api.TransferChanged
		}
		out.Entries = append(out.Entries, o)
	}
	return out, nil
}
