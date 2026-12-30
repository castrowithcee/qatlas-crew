package files

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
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

// step is one entry of a Change.
type step struct {
	// from and to are its paths as the call named them. A new entry has no from.
	from, to string
	// was and is are the same without a link on the way.
	was, is  string
	bin      string // where it is in the trash, for the kit, in place of is
	replaced bool
	over     fs.FileInfo // what was put in its old place, see Covered
	spare    func(context.Context) bool
	info     fs.FileInfo
	record   fileops.Record
	journal  *fileops.Journal
	many     []*step       // the entries of RenameMany, which go back together
	transfer *transferUndo // of an entry of a Transfer, else nil
}

// Change returns what the last Create, Rename, Move or Trash of t did, nil if that cannot be undone.
func (t *Tree) Change() *Change { return t.change }

// note keeps what host did with the one entry to, which was from.
func (t *Tree) note(host fileops.Host, from, to string) {
	t.change = nil
	s := &step{from: from, to: to, journal: host.Journal}
	var ok bool
	if s.record, ok = host.Journal.Last(); !ok || !t.stands(s) {
		return
	}
	if from != "" {
		s.was = path.Join(path.Dir(s.is), path.Base(from))
	}
	t.change = &Change{steps: []*step{s}}
}

// stands finds out what is where the entry of s is now.
func (t *Tree) stands(s *step) bool {
	var err error
	if s.is, err = t.unlinked(s.to); err == nil {
		s.info, err = t.root.Lstat(s.is)
	}
	return err == nil
}

// noteMove adds what Move did with one entry. The caller holds writes.
func (t *Tree) noteMove(kit *Access, s *step) {
	if kit == nil || s.was == "" || !t.stands(s) {
		return
	}
	at := path.Join(kit.root, s.is)
	info, err := kit.Lstat(context.Background(), at)
	if err != nil {
		return
	}
	s.journal = &fileops.Journal{}
	s.record = fileops.Record{Kind: fileops.Move, Entries: []fileops.Entry{{
		Path: at, State: info, From: path.Join(kit.root, s.was), Whole: info.Mode.IsDir(), Replaced: s.replaced,
	}}}
	if t.change == nil {
		t.change = &Change{}
	}
	t.change.steps = append(t.change.steps, s)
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
	if !c.ofTransfer() {
		writes.Lock()
		defer writes.Unlock()
	}
	if len(c.steps) == 1 && c.steps[0].many != nil {
		return t.undoMany(ctx, c, c.steps[0])
	}
	out := make([]Undone, len(c.steps))
	var left []*step
	var gone []Undone
	for i, s := range slices.Backward(c.steps) { // the last may have moved what an earlier one goes back into
		out[i] = Undone{Path: s.to, Replaced: s.replaced}
		if out[i].Err = t.undo(ctx, s, remove); out[i].Err != nil {
			left = append(left, s)
		} else {
			out[i].To = s.from
			if s.transfer != nil {
				gone = append(gone, s.transfer.gone...)
			}
		}
	}
	slices.Reverse(left)
	c.steps = left
	return append(out, gone...)
}

func (t *Tree) undo(ctx context.Context, s *step, remove bool) error {
	if err := t.asLeft(s); err != nil {
		return err
	}
	if s.transfer != nil {
		return t.takeTransferBack(ctx, s, remove)
	}
	aside, err := t.uncover(ctx, s)
	if err != nil {
		return err
	}
	return t.cover(s, aside, t.takeBack(ctx, s, remove))
}

func (t *Tree) takeBack(ctx context.Context, s *step, remove bool) error {
	ctx, stop := context.WithTimeout(ctx, undoTime)
	defer stop()
	a, err := t.Access(ctx, s.record.Kind == fileops.Create || s.bin != "")
	if err != nil {
		return err
	}
	var why error
	undo := fileops.NewUndo(fileops.UndoSpec{
		Record: s.record, Journal: s.journal, TempPrefix: tempPrefix,
		Connect: func(context.Context, string) (fsys.FS, error) { return a, nil },
		Ask: func(_ context.Context, n fileops.NoTrash) (bool, error) {
			why = n.Why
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
		return undoError(f.Err, f.Path == cmp.Or(s.bin, path.Join(a.root, s.is)))
	}
	return errors.Join(status.Err, ctx.Err(), errUnfinished)
}

var errUnfinished = errors.New("it was stopped")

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
func (t *Tree) asLeft(s *step) error {
	for _, rel := range []string{s.is, s.was} {
		if rel == "" {
			continue
		}
		now, err := t.unlinked(rel)
		switch {
		case err != nil:
			return undoError(err, rel == s.is)
		case now != rel:
			return ErrLink
		}
	}
	info, err := t.where(s)
	if errors.Is(err, fs.ErrNotExist) && s.bin != "" {
		return ErrBinned
	}
	if err != nil {
		return undoError(err, true)
	}
	if !os.SameFile(info, s.info) {
		return ErrSince
	}
	return nil
}

func (t *Tree) where(s *step) (fs.FileInfo, error) {
	if s.bin != "" {
		return os.Lstat(fsys.Native("", s.bin))
	}
	return t.root.Lstat(s.is)
}

// undoError says why an entry stays. here says that err is about the entry, not about its old place.
func undoError(err error, here bool) error {
	switch {
	case errors.Is(err, ErrLink):
		return ErrLink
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
		return ErrReadOnly
	}
	return err
}

// WhyKept says why Undo, Trash, Restore or Erase left an entry, without what the system says, which may quote names.
func WhyKept(err error) string {
	if errors.Is(err, ErrAside) {
		return err.Error() // with the name it has now, which is one of our own
	}
	for _, known := range []error{
		ErrSince, ErrGone, ErrTaken, ErrNoFolder, ErrLink, ErrReadOnly, errUnfinished, ErrBinned, ErrNoOrigin, ErrApart,
		ErrRoot, ErrOutside,
		ErrTogether,
		ErrNoRoom,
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
