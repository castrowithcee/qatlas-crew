package transfer

import (
	"context"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Moved is an entry that is only at the target any more. The paths are below the roots.
type Moved struct{ From, To string }

const (
	// maxFinish is how many originals one request removes: each copy is written to the disk before.
	maxFinish = 100
	origKept  = "copied, but the original stays: "
)

// handed is how e is handed over once it is copied.
func (c *copying) handed(e *entry, made bool) api.TransferMoved {
	return api.TransferMoved{Path: path.Join(c.items[e.Index].path, e.Path), To: c.arrival(e).Path, Kind: e.Kind,
		Revision: e.Revision, Target: e.Target, Made: made}
}

// finishing removes the originals after all is copied.
type finishing struct {
	*job
	ctx  context.Context
	to   *link
	held map[key]bool // folders that hold an original that stays
	kept map[int]bool // items of which something stays
}

// finish ends a move. Of an item that is not complete at the target nothing is removed.
func (j *job) finish(ctx context.Context, to *link, all []*entry) error {
	f := &finishing{job: j, ctx: ctx, to: to, held: map[key]bool{}, kept: map[int]bool{}}
	for _, e := range all {
		if !j.done[e.key()] {
			f.kept[e.Index] = true
		}
	}
	whole := slices.DeleteFunc(slices.Clone(all), func(e *entry) bool { return f.kept[e.Index] })
	slices.Reverse(whole) // what a folder holds comes before it
	for part := range slices.Chunk(whole, maxFinish) {
		if err := f.remove(part); err != nil {
			return blame(j.Order.To, err)
		}
	}
	j.change(func() {
		for i, it := range j.items {
			if !it.skip && !f.kept[i] {
				j.items[i].skip = true // for another try
				j.Moved = append(j.Moved, Moved{it.path, path.Join(j.target.Path, it.name)})
			}
		}
	})
	return nil
}

func (f *finishing) remove(part []*entry) error {
	ask := api.TransferFinish{FilesAt: f.target}
	for _, e := range part {
		ask.Entries = append(ask.Entries, f.moves[e.key()])
	}
	got, err := f.to.Finish(f.ctx, ask)
	if err != nil {
		return err
	}
	if len(got.Entries) != len(part) {
		return errAnswer
	}
	for i, e := range part {
		o := got.Entries[i]
		if o.Status == api.TransferDone {
			continue
		}
		f.kept[e.Index] = true
		if above, ok := e.above(); ok {
			f.held[above] = true
		}
		if !f.held[e.key()] { // else what it holds says why
			f.problem(e, origKept+o.Reason)
		}
	}
	return nil
}
