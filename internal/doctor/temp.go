package doctor

import (
	"context"
	"io/fs"
	"os"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
)

// largeTemp is the size from which the temporary folders are worth a look.
const largeTemp = 1 << 30

// checkTemp adds up the temporary folders of the terminals. It follows no link,
// and what it cannot read in time does not count.
func (d Deps) checkTemp(ctx context.Context) ([]kit.Finding, error) {
	const subject = "temporary files of terminals"
	dir := d.Layout.Tmp()
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return ok(subject), nil // none yet, or a link, which qcrew does not use
	}
	ctx, cancel := context.WithTimeout(ctx, tempTimeout)
	defer cancel()
	size := folderSize(ctx, os.DirFS(dir))
	if size < largeTemp {
		return ok(subject), nil
	}
	return problem(kit.SeverityWarning, subject, "they use at least "+SizeText(size)+" in "+clean(dir),
		"Close the terminals you no longer need. Their folders are removed with them."), nil
}

// folderSize adds up the regular files until ctx ends.
func folderSize(ctx context.Context, files fs.FS) (size uint64) {
	_ = fs.WalkDir(files, ".", func(_ string, e fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err != nil || !e.Type().IsRegular() {
			return nil // what cannot be read is passed over
		}
		if info, err := e.Info(); err == nil && info.Size() > 0 {
			size += uint64(info.Size())
		}
		return nil
	})
	return size
}
