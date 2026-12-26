package exchange

import (
	"context"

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
	out.Entries = make([]api.TransferOutcome, len(p.Entries))
	for i, e := range p.Entries {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		out.Entries[i] = outcome(tree.HandOver(folder, files.Handed{Path: e.Path, To: e.To, Kind: files.Kind(e.Kind),
			Revision: e.Revision, Target: e.Target, Made: e.Made}))
	}
	return out, nil
}
