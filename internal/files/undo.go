package files

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// Why Undo leaves an entry as it is, beside ErrLink and ErrReadOnly.
var (
	// ErrSince keeps an entry that is not as the change left it.
	ErrSince = errors.New("it has changed since")
	// ErrGone says that nothing is where the change left the entry.
	ErrGone = errors.New("it is no longer there")
	// ErrTaken keeps an entry whose old name something else has.
	ErrTaken = errors.New("its old place is taken")
	// ErrNoFolder keeps an entry that would go back into a folder that is gone.
	ErrNoFolder = errors.New("the folder it was in is gone")
	// ErrNoTrash keeps an entry that no trash takes. The reason follows it.
	ErrNoTrash = errors.New("no trash takes it")
	// ErrBinned says that an entry of the trash is not the one that was put there or shown, or is gone.
	ErrBinned = errors.New("it is no longer in the trash as before")
)

// undoTime bounds the work on one entry, since a disk that does not answer would hold up all other changes.
const undoTime = time.Minute

// Change is what one call of Create, Rename, RenameMany, Move or Trash or a Transfer did, as far as it is not undone.
type Change struct{ steps []*step }

// Done reports whether everything is undone.
func (c *Change) Done() bool { return len(c.steps) == 0 }

// Elevated reports whether some of it was done with more rights, which it takes to undo it.
func (c *Change) Elevated() bool {
	return slices.ContainsFunc(c.steps, func(s *step) bool { return s.elevated })
}

// With is c and what was done before it, as one change. Either may be nil.
func (c *Change) With(before *Change) *Change {
	if c == nil || before == nil {
		return cmp.Or(c, before)
	}
	return &Change{steps: slices.Concat(before.steps, c.steps)}
}

// step is one entry of a Change.
type step struct {
	elevated bool // see Change.Elevated
	// from and to are its paths as the call named them. A new entry has no from.
	from, to string
	// was and is are the same without a link on the way.
	was, is  string
	bin      string // where it is in the trash, for the kit, in place of is
	replaced bool
	over     fs.FileInfo // what was put in its old place, see Covered
	spare    func(context.Context) bool
	mark     mark
	record   fileops.Record
	journal  *fileops.Journal
	many     []*step       // the entries of RenameMany, which go back together
	transfer *transferUndo // of an entry of a Transfer, else nil
}

// Change returns what the last Create, Rename, Move or Trash of t did, nil if that cannot be undone.
func (t *Tree) Change() *Change { return t.change }

// changed is what the kit has just done with the one entry to, which was from.
func changed(ctx context.Context, way reach, journal *fileops.Journal, from, to string) *Change {
	s := &step{from: from, to: to, journal: journal}
	var ok bool
	if s.record, ok = journal.Last(); !ok || !s.stands(ctx, way) {
		return nil
	}
	if from != "" {
		s.was = path.Join(path.Dir(s.is), path.Base(from))
	}
	return &Change{steps: []*step{s}}
}

// stands finds out what is where the entry of s is now.
func (s *step) stands(ctx context.Context, way reach) bool {
	at, err := way.Path(s.to)
	if err == nil {
		s.is, s.elevated = way.rel(at), elevated(way)
		s.mark, err = way.mark(ctx, at)
	}
	return err == nil
}

// moved is c with what a move did with the entry of s.
func (c *Change) moved(ctx context.Context, way reach, s *step) *Change {
	if s.was == "" || !s.stands(ctx, way) {
		return c
	}
	at := path.Join(way.top(), s.is)
	info, err := way.Lstat(ctx, at)
	if err != nil {
		return c
	}
	s.journal = &fileops.Journal{}
	s.record = fileops.Record{Kind: fileops.Move, Entries: []fileops.Entry{{
		Path: at, State: info, From: path.Join(way.top(), s.was), Whole: info.Mode.IsDir(), Replaced: s.replaced,
	}}}
	return (&Change{steps: []*step{s}}).With(c)
}

// Undone is what became of one entry of a Change.
type Undone struct {
	Path string // before the undo
	To   string // the path it has again, empty for a new entry, which is gone, and for one that stays where it is
	// Replaced says that the change had put it in the place of another entry, which does not come back.
	Replaced bool
	Err      error // why it stays
}

// Undo takes back each entry of c that is as the change left it: one that was moved, renamed or put into the trash gets
// its old place if that is free, and a new one goes into the trash. One that no trash takes stays with ErrNoTrash, or
// with remove is deleted for good. What stays is left in c for another try. It overwrites nothing.
func (t *Tree) Undo(ctx context.Context, c *Change, remove bool) []Undone {
	return c.undo(ctx, remove, func(s *step) (reach, error) {
		if s.elevated {
			return nil, ErrDenied
		}
		return t.Access(ctx, s.trashed())
	})
}

// trashed reports whether the undo of s needs the trash.
func (s *step) trashed() bool {
	return s.record.Kind == fileops.Create || s.bin != "" || s.transfer != nil
}

func (c *Change) undo(ctx context.Context, remove bool, to func(*step) (reach, error)) []Undone {
	if !c.ofTransfer() {
		writes.Lock()
		defer writes.Unlock()
	}
	out := make([][]Undone, len(c.steps))
	var left []*step
	var gone []Undone
	for i, s := range slices.Backward(c.steps) { // the last may have moved what an earlier one goes back into
		way, err := to(s)
		if s.many != nil {
			var back bool
			if out[i], back = undoMany(ctx, way, s, err); !back {
				left = append(left, s)
			}
			continue
		}
		one := Undone{Path: s.to, Replaced: s.replaced}
		if err == nil {
			err = undo(ctx, way, s, remove)
		}
		if one.Err = err; err != nil {
			leftOver(ctx, way)
			left = append(left, s)
		} else {
			one.To = s.from
			if s.transfer != nil {
				gone = append(gone, s.transfer.gone...)
			}
		}
		out[i] = []Undone{one}
	}
	slices.Reverse(left)
	c.steps = left
	return append(slices.Concat(out...), gone...)
}

func undo(ctx context.Context, way reach, s *step, remove bool) error {
	if err := asLeft(ctx, way, s); err != nil {
		return err
	}
	if s.transfer != nil {
		return takeTransferBack(ctx, way, s, remove)
	}
	if s.over == nil {
		return takeBack(ctx, way, s, remove)
	}
	t := way.(*Access).tree
	aside, err := t.uncover(ctx, s)
	if err != nil {
		return err
	}
	return t.cover(s, aside, takeBack(ctx, way, s, remove))
}

func takeBack(ctx context.Context, way reach, s *step, remove bool) error {
	ctx, stop := context.WithTimeout(ctx, undoTime)
	defer stop()
	var why error
	undo := fileops.NewUndo(fileops.UndoSpec{
		Record: s.record, Journal: s.journal, TempPrefix: tempPrefix,
		Connect: func(context.Context, string) (fsys.FS, error) { return way, nil },
		Ask: func(_ context.Context, n fileops.NoTrash) (bool, error) {
			why = n.Why
			if remove {
				forGood(way)
			}
			return remove, nil
		},
	})
	status := finished(ctx, undo.Run)
	switch {
	case status.State == jobs.Done:
		return nil
	case why != nil && !remove:
		return fmt.Errorf("%w: %w", ErrNoTrash, why)
	case len(status.Failures) > 0:
		f := status.Failures[0]
		return undoError(f.Err, f.Path == cmp.Or(s.bin, path.Join(way.top(), s.is)))
	}
	return errors.Join(serviceError(status.Err), ctx.Err(), ErrUnfinished)
}

// ErrUnfinished says that an entry was not reached.
var ErrUnfinished = errors.New("it was stopped")

// finished runs a job of the kit and returns how it ended.
func finished(ctx context.Context, run func(context.Context, *jobs.Progress) error) jobs.Status {
	return followed(ctx, run, func(jobs.Status) {})
}

// reportEvery is how often followed reports.
const reportEvery = 100 * time.Millisecond

// followed is finished, and tells report how the job stands meanwhile.
func followed(ctx context.Context, run func(context.Context, *jobs.Progress) error, report func(jobs.Status)) jobs.Status {
	var queue jobs.Queue
	ended := make(chan jobs.Status, 1)
	queue.Add(jobs.Spec{
		Run:   func(_ context.Context, p *jobs.Progress) error { return run(ctx, p) },
		Ended: func(s jobs.Status) { ended <- s },
	})
	tick := time.NewTicker(reportEvery)
	defer tick.Stop()
	for {
		select {
		case s := <-ended:
			report(s)
			return s
		case <-tick.C:
			report(queue.List()[0])
		}
	}
}

// asLeft checks what the kit does not: that the entry is the same one, and that no link has come into the way.
func asLeft(ctx context.Context, way reach, s *step) error {
	for _, rel := range []string{s.is, s.was} {
		if rel == "" {
			continue
		}
		at, err := way.Path(rel)
		switch {
		case err != nil:
			return undoError(err, rel == s.is)
		case at != path.Join(way.top(), rel):
			return ErrLink
		}
	}
	now, err := way.mark(ctx, cmp.Or(s.bin, path.Join(way.top(), s.is)))
	switch {
	case missing(err) && s.bin != "":
		return ErrBinned
	case err != nil:
		return undoError(err, true)
	case !now.same(s.mark):
		return ErrSince
	}
	return nil
}

// undoError says why an entry stays. here says that err is about the entry, not about its old place.
func undoError(err error, here bool) error {
	switch {
	case errors.Is(err, ErrLink):
		return ErrLink
	case errors.Is(err, context.Canceled):
		return ErrUnfinished
	case errors.Is(err, fsys.ErrChanged):
		return ErrSince
	case errors.Is(err, fsys.ErrExist):
		return ErrTaken
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fsys.ErrNotExist):
		if here {
			return ErrGone
		}
		return ErrNoFolder
	case errors.Is(err, fs.ErrPermission), errors.Is(err, fsys.ErrPermission):
		return ErrDenied
	}
	return serviceError(err)
}

// WhyKept says why Undo, Trash, Restore or Erase left an entry, without what the system says, which may quote names.
func WhyKept(err error) string {
	if errors.Is(err, ErrAside) {
		return err.Error() // with the name it has now, which is one of our own
	}
	for _, known := range []error{
		ErrSince, ErrGone, ErrTaken, ErrNoFolder, ErrLink, ErrReadOnly, ErrUnfinished, ErrBinned, ErrNoOrigin, ErrApart,
		ErrRoot, ErrOutside,
		ErrTogether, ErrShared,
		ErrNoRoom, ErrEnded,
		trash.ErrForeign, trash.ErrFileSystem, trash.ErrInTrash, trash.ErrOff, trash.ErrTooLarge,
	} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	var interim ErrInterim
	if errors.As(err, &interim) {
		return interim.Error()
	}
	if errors.Is(err, ErrNoTrash) {
		return "the trash cannot be used"
	}
	return "the system refused it"
}
