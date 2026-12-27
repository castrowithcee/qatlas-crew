package remotefs

import (
	"context"
	"io/fs"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// StatBatch returns one entry per name, in the order of names, nil for one that it cannot report. Size and time are
// those of Stat. Files are asked about in one request, links one by one. It implements preview.BatchStatFS of
// qatlas-kit.
//
// Names are meant to be files: a folder among them makes the server walk the start of the tree below it.
func (f *FS) StatBatch(ctx context.Context, names []string) ([]fs.FileInfo, error) {
	out := make([]fs.FileInfo, len(names))
	var paths []string
	var at []int // of each path in names
	for i, name := range names {
		if askable(name) {
			paths, at = append(paths, name), append(at, i)
		}
	}
	for start := 0; start < len(paths); {
		asked := paths[start:min(start+api.MaxTransferEntries, len(paths))]
		got, err := f.list(ctx, asked, nil)
		if err != nil {
			return nil, err
		}
		last := -1
		for _, e := range got.Entries {
			if e.Index < 0 || e.Index >= len(asked) {
				return nil, errAnswer
			}
			last = max(last, e.Index)
			if e.Path == "" {
				out[at[start+e.Index]] = f.described(ctx, asked[e.Index], e)
			}
		}
		switch {
		case got.Cursor == nil:
			start += len(asked)
		case last < 0:
			return nil, errAnswer
		default:
			// What is left of a folder is of no interest, so the next request starts after it.
			start += last + 1
		}
	}
	return out, ctx.Err()
}

// askable reports that name can be a path of files.transfer.list.
func askable(name string) bool {
	if !fs.ValidPath(name) || name == "." || len(name) > maxTarget {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if !named(part) {
			return false
		}
	}
	return true
}

// described is what StatBatch says about the entry of name, nil if Stat would fail.
func (f *FS) described(ctx context.Context, name string, e api.TransferEntry) fs.FileInfo {
	switch e.Kind {
	case api.FileKindDir:
		return folderInfo(name)
	case api.FileKindLink:
		if i, err := f.stat(ctx, name); err == nil {
			return i
		}
		return nil
	}
	if i, err := fileInfo(name, e); err == nil {
		return i
	}
	return nil
}
