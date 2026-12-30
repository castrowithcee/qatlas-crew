package exchange

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

// Folder lists a folder, in parts.
func (f *Files) Folder(_ context.Context, p api.FilesList) (out api.FileList, err error) {
	tree, root, err := f.Open(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = tree.Close() }()
	entries, more, err := tree.List(p.Path)
	if err != nil {
		return out, Refused(err)
	}
	out = ListPart(root, entries, more, p)
	out.ReadOnly = tree.InArchive(p.Path, true)
	return out, nil
}

// ListPart puts as many entries from p.Offset on into the answer as fit.
func ListPart(root string, entries []files.Entry, more bool, p api.FilesList) api.FileList {
	// The entries hold the time to the nanosecond, so a quick change is not missed.
	sum := sha256.Sum256(fmt.Appendf(nil, "%#v", entries))
	out := api.FileList{Root: root, Revision: hex.EncodeToString(sum[:16]), Entries: []api.FileEntry{}}
	if out.Revision == p.Revision {
		out.Unchanged = true
		return out
	}
	out.Total, out.Truncated = len(entries), more
	size := 0
	for i := max(0, p.Offset); i < len(entries); i++ {
		e := entries[i]
		wire := api.FileEntry{
			Name: e.Name, Kind: string(e.Kind), Size: e.Size, Modified: millis(e.Modified),
			Hidden: e.Hidden, Target: e.Target, OpenDir: e.OpenDir, Broken: e.Broken, Owner: e.Owner, Archive: e.Archive,
		}
		b, _ := json.Marshal(wire)
		if size += len(b) + 1; size > maxAnswer {
			out.Next = i
			break
		}
		out.Entries = append(out.Entries, wire)
	}
	return out
}

// millis leaves out a time that is not known.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// Sum computes the checksums of files of this machine.
func (f *Files) Sum(ctx context.Context, p api.FilesSum) (api.FileSums, error) {
	return f.each(ctx, p, func(tree *files.Tree, rel string) (string, error) { return tree.Sum(ctx, rel) })
}

// Readable says which files of this machine can be read, without reading them.
func (f *Files) Readable(ctx context.Context, p api.FilesSum) (api.FileSums, error) {
	return f.each(ctx, p, func(tree *files.Tree, rel string) (string, error) { return "", tree.Readable(rel) })
}

func (f *Files) each(ctx context.Context, p api.FilesSum, of func(*files.Tree, string) (string, error)) (out api.FileSums, err error) {
	if len(p.Paths) == 0 || len(p.Paths) > api.MaxTransferEntries {
		return out, invalid("between 1 and %d paths", api.MaxTransferEntries)
	}
	tree, root, err := f.Open(p.FilesAt)
	if err != nil {
		return out, err
	}
	defer func() { _ = tree.Close() }()
	out = api.FileSums{Root: root, Sums: make([]api.FileSum, len(p.Paths))}
	for i, rel := range p.Paths {
		sum, err := of(tree, rel)
		switch {
		case ctx.Err() != nil: // nobody waits for the rest
			return out, ctx.Err()
		case err != nil:
			out.Sums[i].Reason = Reason(err)
		default:
			out.Sums[i].Sum = sum
		}
	}
	return out, nil
}
