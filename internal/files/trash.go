package files

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// binned is an entry on its way into the trash.
type binned struct {
	rel, name string // as asked for, and without a link on the way
	at        string // its path for the kit
	info      fs.FileInfo
}

// Trash moves the entries paths into the trash of this machine and says what became of each, in the order asked for. A
// link goes there without what it leads to. An entry that no trash takes stays with ErrNoTrash. Change takes back the
// others.
func (t *Tree) Trash(ctx context.Context, paths []string) []Outcome {
	writes.Lock()
	defer writes.Unlock()
	t.change = nil
	out := make([]Outcome, len(paths))
	a, err := t.Access(ctx, true)
	if err != nil {
		err = fmt.Errorf("%w: %w", ErrNoTrash, err)
	}
	all := make([]binned, len(paths))
	var going []string
	for i, p := range paths {
		if out[i] = (Outcome{Path: p, Err: err}); err != nil {
			continue
		}
		if all[i], out[i].Err = t.binned(a, p); out[i].Err == nil {
			going = append(going, all[i].at)
		}
	}
	if len(going) == 0 {
		return out
	}
	kept := map[string]error{}
	journal := &fileops.Journal{}
	deletion := fileops.NewDeletion(fileops.DeleteSpec{
		Paths: going, Journal: journal,
		Connect: func(context.Context, string) (fsys.FS, error) { return a, nil },
		Ask: func(_ context.Context, n fileops.NoTrash) (bool, error) {
			for _, at := range n.Paths {
				kept[at] = fmt.Errorf("%w: %w", ErrNoTrash, n.Why)
			}
			return false, nil
		},
	})
	status := finished(ctx, deletion.Run)
	for _, f := range status.Failures {
		kept[f.Path] = undoError(f.Err, true)
	}
	gone, _ := deletion.Gone()
	for i := range out {
		if out[i].Err == nil {
			out[i].Err = became(all[i].at, gone, kept, status)
		}
	}
	if record, ok := journal.Last(); ok {
		t.change = binChange(record, all)
	}
	return out
}

func (t *Tree) binned(a *Access, rel string) (binned, error) {
	b := binned{rel: rel}
	var err error
	if b.name, err = t.unlinked(rel); err == nil {
		b.at = path.Join(a.root, b.name)
		b.info, err = t.root.Lstat(b.name)
	}
	return b, undoError(err, true)
}

// became is why the entry at stays, nil if it or a folder above it is in the trash.
func became(at string, gone []string, kept map[string]error, status jobs.Status) error {
	for _, dir := range gone {
		if under(at, dir) {
			return nil
		}
	}
	for dir, err := range kept {
		if under(at, dir) {
			return err
		}
	}
	if status.State == jobs.Failed && status.Err != nil { // before the first entry
		return fmt.Errorf("%w: %w", ErrNoTrash, status.Err)
	}
	return errUnfinished
}

// binChange takes back each entry of record by itself.
func binChange(record fileops.Record, all []binned) *Change {
	c := &Change{}
	for _, e := range record.Entries {
		i := slices.IndexFunc(all, func(b binned) bool { return b.at == e.From })
		if i < 0 {
			continue
		}
		b, one := all[i], record
		one.Entries = []fileops.Entry{e}
		c.steps = append(c.steps, &step{
			from: b.rel, to: b.rel, was: b.name, bin: e.Path, info: b.info, record: one, journal: &fileops.Journal{},
		})
	}
	if c.Done() {
		return nil
	}
	return c
}
