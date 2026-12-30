package files

import (
	"context"
	"errors"
	"fmt"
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
	mark      mark
}

// Trash moves the entries paths into the trash of this machine and says what became of each, in the order asked for. A
// link goes there without what it leads to. An entry that no trash takes stays with ErrNoTrash. Change takes back the
// others.
func (t *Tree) Trash(ctx context.Context, paths []string) []Outcome {
	writes.Lock()
	defer writes.Unlock()
	a, err := t.Access(ctx, true)
	if err != nil {
		t.change = nil
		return failed(paths, fmt.Errorf("%w: %w", ErrNoTrash, err))
	}
	var out []Outcome
	out, t.change = binAll(ctx, a, paths)
	for i, o := range out {
		// On a file system without a trash of the user, one of root may take what the user may not even move.
		if errors.Is(o.Err, ErrNoTrash) && Denied(o.Err) {
			if at, err := a.Path(o.Path); err == nil && !mayChange(path.Dir(at)) {
				out[i].Err = ErrDenied
			}
		}
	}
	return out
}

// failed is the outcome of an operation that could not begin.
func failed(paths []string, err error) []Outcome {
	out := make([]Outcome, len(paths))
	for i, p := range paths {
		out[i] = Outcome{Path: p, Err: err}
	}
	return out
}

func binAll(ctx context.Context, way reach, paths []string) ([]Outcome, *Change) {
	out := failed(paths, nil)
	all := make([]binned, len(paths))
	var going []string
	for i, p := range paths {
		if all[i], out[i].Err = toBin(ctx, way, p); out[i].Err == nil {
			going = append(going, all[i].at)
		}
	}
	if len(going) == 0 {
		return out, nil
	}
	kept := map[string]error{}
	journal := &fileops.Journal{}
	deletion := fileops.NewDeletion(fileops.DeleteSpec{
		Paths: going, Journal: journal,
		Connect: func(context.Context, string) (fsys.FS, error) { return way, nil },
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
	record, ok := journal.Last()
	if !ok {
		return out, nil
	}
	return out, binChange(record, all, elevated(way))
}

func toBin(ctx context.Context, way reach, rel string) (binned, error) {
	b := binned{rel: rel}
	var err error
	if b.at, err = way.Path(rel); err == nil {
		b.name = way.rel(b.at)
		b.mark, err = way.mark(ctx, b.at)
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
	if errors.Is(status.Err, fsys.ErrDisconnected) || errors.Is(status.Err, context.Canceled) {
		return undoError(status.Err, true)
	}
	if status.State == jobs.Failed && status.Err != nil { // before the first entry
		return fmt.Errorf("%w: %w", ErrNoTrash, status.Err)
	}
	return ErrUnfinished
}

// binChange takes back each entry of record by itself.
func binChange(record fileops.Record, all []binned, elevated bool) *Change {
	c := &Change{}
	for _, e := range record.Entries {
		i := slices.IndexFunc(all, func(b binned) bool { return b.at == e.From })
		if i < 0 {
			continue
		}
		b, one := all[i], record
		one.Entries = []fileops.Entry{e}
		c.steps = append(c.steps, &step{
			from: b.rel, to: b.rel, was: b.name, bin: e.Path, mark: b.mark, record: one, journal: &fileops.Journal{},
			elevated: elevated,
		})
	}
	if c.Done() {
		return nil
	}
	return c
}
