package files

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// maxGoneNamed bounds how many files a Transfer has replaced within a folder are named after its undo.
const maxGoneNamed = 100

// stepOf is what Undo needs to take back the entry it, nil if nothing of it is new.
func (t *Transfer) stepOf(ctx context.Context, it *transferItem) *step {
	if it.kit == nil {
		return nil
	}
	record, ok := it.journal.Last()
	it.put = ""
	if placed := it.kit.Placed(); len(placed) > 0 {
		it.put = placed[0]
	} else if ok && len(record.Entries) > 0 {
		it.put = t.within(record.Entries[0].Path)
	}
	if !ok || it.put == "" {
		return nil
	}
	to := below(t.order.Into, t.into, it.put)
	s := &step{to: to, record: record, journal: it.journal, transfer: &transferUndo{apart: map[string]bool{}}}
	if t.order.Move {
		s.from, s.was = it.path, t.source.rel(it.at)
	}
	for _, e := range record.Entries {
		switch {
		case !e.Replaced:
		case e.Path == it.put:
			s.replaced = true
		case len(s.transfer.gone) < maxGoneNamed:
			gone := Undone{Path: to + e.Path[len(it.put):], Replaced: true}
			if s.from != "" {
				gone.To = t.named(it, e.From)
			}
			s.transfer.gone = append(s.transfer.gone, gone)
		}
	}
	if !s.stands(ctx, t.target) {
		return nil
	}
	return s
}

// transferUndo is what a step of a Transfer has besides.
type transferUndo struct {
	gone []Undone // the files that were replaced within a folder

	// back goes on with what an earlier try has moved back only in part, nil if there was none.
	back  *fileops.Undo
	files fsys.FS         // of this try
	apart map[string]bool // see mover
}

// ofTransfer reports that c is what a Transfer did. It may be large and lie on another file system, so its undo has no
// limit of time and holds up no other change.
func (c *Change) ofTransfer() bool { return len(c.steps) > 0 && c.steps[0].transfer != nil }

// takeTransferBack puts copies into the trash, and moves back what a Transfer has moved.
func takeTransferBack(ctx context.Context, way reach, s *step, remove bool) error {
	u := s.transfer
	u.files = way
	at := path.Join(way.top(), s.is)
	if s.record.Kind == fileops.Move {
		m := newMover(way, at, path.Dir(path.Join(way.top(), s.was)), u.apart)
		for _, e := range s.record.Left {
			m.again[e.Path] = true
		}
		u.files = m
	}
	var why error
	undo := u.back
	if undo == nil {
		undo = fileops.NewUndo(fileops.UndoSpec{
			Record: s.record, Journal: s.journal, TempPrefix: tempPrefix,
			Connect: func(context.Context, string) (fsys.FS, error) { return u.files, nil },
			Ask: func(_ context.Context, n fileops.NoTrash) (bool, error) {
				why = n.Why
				if remove {
					forGood(way)
				}
				return remove, nil
			},
		})
	}
	// Before the kit removes what it has copied back, it looks at it again. It does not before it deletes a copy.
	if s.record.Kind == fileops.Move && !slices.ContainsFunc(s.record.Entries, func(e fileops.Entry) bool { return e.FromStays }) {
		u.back = undo
	}
	status := finished(ctx, undo.Run)
	switch {
	case status.State == jobs.Done:
		return nil
	case why != nil && !remove:
		// Some may have gone. The rest is checked again before it is deleted.
		s.record.Entries = slices.DeleteFunc(s.record.Entries, func(e fileops.Entry) bool {
			_, err := way.Lstat(ctx, e.Path)
			return errors.Is(err, fsys.ErrNotExist)
		})
		return fmt.Errorf("%w: %w", ErrNoTrash, why)
	case len(status.Failures) > 0:
		f := status.Failures[0]
		return transferKept(f.Err, f.Path, at)
	}
	return cmp.Or(ctx.Err(), serviceError(status.Err), ErrUnfinished)
}

// transferKept says why the entry at stays because of name, which is it, one below it or an old place.
func transferKept(err error, name, at string) error {
	switch {
	case name != at && under(name, at) && errors.Is(err, fsys.ErrNotExist):
		return ErrSince
	case errors.Is(err, fsys.ErrNoSpace):
		return ErrNoRoom
	}
	return undoError(err, name == at)
}

// Ways are those of a Run for Guard, also of what an earlier one has left in the folder.
func (t *Transfer) Ways() []Way {
	into := path.Join(t.order.To, t.order.Into)
	ways := []Way{{Path: into, Follow: true}}
	for _, p := range t.order.Paths {
		if _, err := Check(p); err != nil {
			continue // it does not go
		}
		ways = append(ways, Way{Path: path.Join(t.order.From, p), Deep: true})
		if t.order.Taken == Replace {
			ways = append(ways, Way{Path: path.Join(into, path.Base(p)), Deep: true})
		}
	}
	for _, it := range t.items {
		if it.put != "" {
			ways = append(ways, Way{Path: it.put, Deep: true})
		}
	}
	return ways
}
