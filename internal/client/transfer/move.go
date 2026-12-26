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
	left map[int]int  // how many originals of an item are still to be removed
}

// finish ends a move. Of an item that is not complete at the target nothing is removed.
func (j *job) finish(ctx context.Context, to *link, all []*entry) error {
	f := &finishing{job: j, ctx: ctx, to: to, held: map[key]bool{}, kept: map[int]bool{}, left: map[int]int{}}
	for _, e := range all {
		if !j.done[e.key()] {
			f.kept[e.Index] = true
		}
	}
	whole := slices.DeleteFunc(slices.Clone(all), func(e *entry) bool { return f.kept[e.Index] })
	slices.Reverse(whole) // what a folder holds comes before it
	for _, e := range whole {
		f.left[e.Index]++
	}
	for part := range slices.Chunk(whole, maxFinish) {
		if err := f.remove(part); err != nil {
			return blame(j.Order.To, err)
		}
	}
	return nil
}

// gone notes that an original is removed, and with the last one that its item has moved.
func (f *finishing) gone(e *entry) {
	if f.left[e.Index]--; f.left[e.Index] > 0 || f.kept[e.Index] {
		return
	}
	it := &f.items[e.Index]
	it.skip = true // for another try
	f.change(func() { f.Moved = append(f.Moved, Moved{it.path, path.Join(f.target.Path, it.name)}) })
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
			f.gone(e)
			continue
		}
		f.kept[e.Index] = true
		if above, ok := e.above(); ok {
			f.held[above] = true
		}
		if f.held[e.key()] { // what it holds says why
			continue
		}
		f.problem(e, origKept+o.Reason)
		if o.Status == api.TransferChanged { // another try copies it again
			f.former[e.key()] = f.moves[e.key()].Revision
			delete(f.done, e.key())
			delete(f.moves, e.key())
		}
	}
	return nil
}
