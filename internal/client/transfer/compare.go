package transfer

import (
	"context"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// Besides Side, the Sides of this package have what it takes to compare folders.

// CanSum reports that the server computes checksums.
func (s *server) CanSum() bool { return s.conn.Agreed().Has(proto.CapFileSums) }

// Folder lists a folder.
func (s *server) Folder(ctx context.Context, p api.FilesList) (api.FileList, error) {
	return request[api.FileList](ctx, s, api.MethodFilesList, p)
}

// Sum asks for the checksums of files.
func (s *server) Sum(ctx context.Context, p api.FilesSum) (api.FileSums, error) {
	return request[api.FileSums](ctx, s, api.MethodFilesSum, p)
}
