package files

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/archivefs"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

var (
	// ErrIntoItself refuses to copy or move a folder into itself.
	ErrIntoItself = errors.New("a folder cannot go into itself")
	// ErrSameFile refuses to replace a file with itself under another name.
	ErrSameFile = errors.New("source and destination are the same file")
	// ErrTwoFolders refuses a move between two folders that were opened apart.
	ErrTwoFolders = errors.New("a move stays below one folder")
)

// Decision is what to do with the names that are taken.
type Decision int

const (
	// KeepBoth gives the new entry another name.
	KeepBoth Decision = iota
	// Replace replaces files and links and joins folders.
	Replace
	Skip
)

// TransferOrder says what to copy or move within this machine.
type TransferOrder struct {
	// From is the folder that Paths are below, and Into is a folder below To. Both are bounds of their own: nothing
	// leads out of them.
	From, To, Into string
	Paths          []string
	Move           bool
	// Taken is about the names Asked, which a person was told about. Nothing of another name is ever replaced: an entry
	// whose name something else has taken meanwhile gets another one.
	Taken Decision
	Asked []string
}

// Transfer copies entries within this machine, or moves them, also to another file system. A file appears only once it
// is complete, and a stop leaves no half ones. Each entry goes by itself: of one that cannot move as a whole nothing is
// removed. A copy beside its original gets another name.
type Transfer struct {
	order TransferOrder
	items []*transferItem // in the order asked for, nil before the first use

	// The rest is for one use.
	source, target reach
	into           string // for the kit
	packed         *archivefs.FS
	close          func()
}

type transferItem struct {
	path string // as asked for
	at   string // for the kit
	err  error  // why it cannot be found
	// by is the one that takes it along, nil for one that goes by itself.
	by     *transferItem
	packed bool // it lies in an archive
	// first says that no earlier one has the same name, and asked that the person decided about it.
	first, asked bool

	kit           *fileops.Transfer
	journal       *fileops.Journal
	progress      *jobs.Progress
	seen          map[string]bool // the names the kit has asked about in this run
	refused       []jobs.Failure
	failed        []jobs.Failure
	done, skipped bool
	apart         map[string]bool // see mover
	put           string          // where it is, for the kit
	step          *step           // of what is there, for Undo
	elevated      bool            // more rights than those of this process have worked on it
	count         TransferCount
}

// TransferCount is how much there is, folders and links included.
type TransferCount struct {
	Entries int
	Bytes   int64
}

// TransferState is how far a Transfer is.
type TransferState struct {
	Done, All TransferCount
	Now       string // the entry in work
}

// TakenName is a name that is taken.
type TakenName struct {
	Name string
	Kind Kind // of what has it
}

// Transferred is what became of one of the paths of an order.
type Transferred struct {
	Path string
	To   string // its new path, empty if there is none
	// Done says that all of it is there. It is false with To for a part.
	Done    bool
	Skipped bool
}

// Untransferred is an entry that stayed out.
type Untransferred struct {
	Path string // below the folder From
	Err  error
}

// TransferResult says how a run of a Transfer went.
type TransferResult struct {
	Entries []Transferred
	Left    []Untransferred
	Change  *Change // for Undo with the folder To, nil if nothing is new
}

// NewTransfer returns the transfer. It does nothing before Taken or Run, one of which may run at a time.
func NewTransfer(o TransferOrder) (*Transfer, error) {
	if o.Move && o.From != o.To {
		return nil, ErrTwoFolders
	}
	if _, err := Check(o.Into); err != nil {
		return nil, err
	}
	return &Transfer{order: o}, nil
}

// own are the entries that go by themselves.
func (t *Transfer) own() []*transferItem {
	return slices.DeleteFunc(slices.Clone(t.items), func(it *transferItem) bool { return it.err != nil || it.by != nil })
}

// Taken returns the names of entries that something else has in the folder.
// more may be nil. It looks where this process may not.
func (t *Transfer) Taken(ctx context.Context, more *Elevated) ([]TakenName, error) {
	err := t.open(ctx, nil)
	if more != nil && (Denied(err) || err == nil && slices.ContainsFunc(t.items, (*transferItem).lacking)) {
		if err == nil {
			t.close()
		}
		err = t.open(ctx, more)
	}
	if err != nil {
		return nil, err
	}
	defer t.close()
	var out []TakenName
	for _, it := range t.own() {
		if !it.first || path.Dir(it.at) == t.into {
			continue
		}
		if there, err := t.standing(ctx, it); err == nil {
			out = append(out, TakenName{Name: path.Base(it.at), Kind: kindOf(there.Mode)})
		}
	}
	return out, ctx.Err()
}

// standing is what has the name of it in the folder.
func (t *Transfer) standing(ctx context.Context, it *transferItem) (fsys.Info, error) {
	return t.target.Lstat(ctx, path.Join(t.into, path.Base(it.at)))
}

// lacking reports whether something of it is left for want of rights.
func (it *transferItem) lacking() bool {
	lacks := func(err error) bool { return Denied(err) || errors.Is(serviceError(err), ErrEnded) }
	return !it.done && (lacks(it.err) || slices.ContainsFunc(it.failed, func(f jobs.Failure) bool { return lacks(f.Err) }))
}

// Run does what an earlier run has not done yet, and tells report now and then how far it is. What is left for want of
// rights goes on with those of more, if that is not nil. An error means that nothing could begin. The end of ctx stops
// it, and the result then says what is there all the same.
func (t *Transfer) Run(ctx context.Context, more *Elevated, report func(TransferState)) (TransferResult, error) {
	err := t.pass(ctx, nil, true, report)
	if more != nil && ctx.Err() == nil && (Denied(err) || err == nil && slices.ContainsFunc(t.items, (*transferItem).lacking)) {
		switch again := t.pass(ctx, more, err != nil, report); {
		case err != nil:
			err = again
		case again != nil:
			for _, it := range t.items {
				if it.lacking() {
					it.failed = []jobs.Failure{{Path: it.at, Err: again}}
				}
			}
		}
	}
	if err != nil {
		return TransferResult{}, err
	}
	return t.result(), nil
}

// pass works on what is left, or without all only on what lacks rights.
func (t *Transfer) pass(ctx context.Context, more *Elevated, all bool, report func(TransferState)) error {
	lacking := map[*transferItem]bool{}
	for _, it := range t.items {
		lacking[it] = it.lacking()
	}
	if err := t.open(ctx, more); err != nil {
		return err
	}
	defer t.close()
	todo := func(it *transferItem) bool { return !it.done && (all || lacking[it]) }
	state := t.count(ctx, todo, report)
	for _, it := range t.own() {
		if ctx.Err() == nil && todo(it) {
			it.elevated = it.elevated || more != nil
			t.carry(ctx, it, &state, report)
		}
	}
	for _, it := range t.own() {
		if it.elevated == (more != nil) {
			it.step = t.stepOf(ctx, it)
		}
	}
	return nil
}

// count finds out how much there is, and leaves out what the person wants to skip.
func (t *Transfer) count(ctx context.Context, todo func(*transferItem) bool, report func(TransferState)) (state TransferState) {
	for _, it := range t.own() {
		if t.order.Taken == Skip && it.asked && it.first && todo(it) {
			if _, err := t.standing(ctx, it); err == nil {
				it.done, it.skipped = true, true
				continue
			}
		}
		if !it.done {
			it.count = TransferCount{}
			it.count.add(ctx, t.way(it), it.at)
		} else {
			state.Done.plus(it.count)
		}
		state.All.plus(it.count)
		report(state)
	}
	return state
}

func (c *TransferCount) plus(o TransferCount) {
	c.Entries += o.Entries
	c.Bytes += o.Bytes
}

// add counts the entry at with all it holds. What cannot be read is told by the transfer itself.
func (c *TransferCount) add(ctx context.Context, files fsys.FS, at string) {
	info, err := files.Lstat(ctx, at)
	if err == nil {
		c.below(ctx, files, at, info)
	}
}

func (c *TransferCount) below(ctx context.Context, files fsys.FS, at string, info fsys.Info) {
	c.Entries++
	switch {
	case info.Mode.IsRegular():
		c.Bytes += info.Size
	case info.Mode.IsDir():
		found, _ := fsys.Entries(ctx, files, at)
		for name, one := range found {
			c.below(ctx, files, path.Join(at, name), one)
		}
	}
}

// carry copies or moves one entry.
func (t *Transfer) carry(ctx context.Context, it *transferItem, state *TransferState, report func(TransferState)) {
	before := state.Done
	status := t.run(ctx, it, func(s jobs.Status) {
		state.Done = before
		state.Done.plus(TransferCount{min(s.Files, it.count.Entries), min(s.Bytes, it.count.Bytes)})
		state.Now = t.named(it, s.Now)
		report(*state)
	})
	if it.done = status.State == jobs.Done; it.done {
		state.Done = before
		state.Done.plus(it.count)
	}
	it.skipped = it.done && len(it.kit.Placed()) == 0
	if it.failed = status.Failures; len(it.failed) == 0 && !it.done && ctx.Err() == nil {
		it.failed = []jobs.Failure{{Path: it.at, Err: status.Err}}
	}
	report(*state)
}

func (t *Transfer) run(ctx context.Context, it *transferItem, report func(jobs.Status)) jobs.Status {
	for {
		if it.kit == nil {
			it.journal, it.refused = &fileops.Journal{}, nil
			it.kit = fileops.NewTransfer(fileops.TransferSpec{
				Move: t.order.Move, Paths: []string{it.at}, Dir: t.into, Journal: it.journal, TempPrefix: tempPrefix,
				Connect: func(context.Context, string) (fsys.FS, error) { return t.way(it), nil },
				Ask:     func(_ context.Context, c fileops.Conflict) (fileops.Answer, error) { return t.decide(it, c), nil },
			})
		}
		it.seen = map[string]bool{}
		status := followed(ctx, func(ctx context.Context, p *jobs.Progress) error {
			it.progress = p
			for _, f := range it.refused { // the kit has settled these in an earlier run
				p.Fail(f.Path, f.Err)
			}
			return it.kit.Run(ctx, p)
		}, report)
		if !errors.Is(status.Err, fileops.ErrUndone) {
			return status
		}
		it.kit = nil // it was taken back since, so all of it goes again
	}
}

// decide answers the kit about a name that is taken. Only what the person was asked about gives way.
func (t *Transfer) decide(it *transferItem, c fileops.Conflict) fileops.Answer {
	top := c.Path == path.Join(t.into, path.Base(it.at))
	again := it.seen[c.Path]
	it.seen[c.Path] = true
	var why error
	switch {
	case top && (!it.first || !it.asked || t.order.Taken == KeepBoth):
		return fileops.Answer{Choice: fileops.KeepBoth}
	case top && t.order.Taken == Skip:
		return fileops.Answer{Choice: fileops.Skip}
	case !it.asked || t.order.Taken != Replace: // it came into the new folder just now
		why = ErrExists
	case again:
		why = ErrMeanwhile
	case c.Kind == fileops.Mixed || kindOf(c.Old.Mode) == KindOther:
		why = ErrOtherKind
	default:
		return fileops.Answer{Choice: fileops.Replace}
	}
	f := jobs.Failure{Path: it.at + strings.TrimPrefix(c.Path, t.within(c.Path)), Err: why}
	it.refused = append(it.refused, f)
	it.progress.Fail(f.Path, f.Err)
	return fileops.Answer{Choice: fileops.Skip}
}

// within is the entry of the folder that name is, or that holds it.
func (t *Transfer) within(name string) string { return entryBelow(t.into, name) }

func entryBelow(dir, name string) string {
	first, _, _ := strings.Cut(strings.TrimPrefix(name[len(dir):], "/"), "/")
	return path.Join(dir, first)
}

// named is a path of the kit as the person knows it.
func (t *Transfer) named(it *transferItem, at string) string {
	if under(at, it.at) {
		return it.path + at[len(it.at):]
	}
	return it.path
}

func (t *Transfer) result() TransferResult {
	var out TransferResult
	var steps []*step
	for _, it := range t.own() {
		if it.step != nil {
			steps = append(steps, it.step)
		}
	}
	if len(steps) > 0 {
		out.Change = &Change{steps: steps}
	}
	for _, it := range t.items {
		if it.err != nil {
			out.Left = append(out.Left, Untransferred{it.path, transferError(it.err)})
			out.Entries = append(out.Entries, Transferred{Path: it.path})
			continue
		}
		by := cmp.Or(it.by, it)
		one := Transferred{Path: it.path, Done: by.done && !by.skipped, Skipped: by.skipped}
		if by.put != "" {
			one.To = below(t.order.Into, t.into, by.put) + it.at[len(by.at):]
		}
		out.Entries = append(out.Entries, one)
		if it.by == nil && !it.done {
			for _, f := range it.failed {
				out.Left = append(out.Left, Untransferred{t.named(it, f.Path), transferError(f.Err)})
			}
		}
	}
	return out
}

// transferError is err in the words of this package, without what the system says.
func transferError(err error) error {
	if said := archiveFailed(err); slices.Contains(ArchiveErrors, said) {
		return said
	}
	for _, known := range []error{
		errLinked, errUnwritten, ErrNoCopy, ErrExists, ErrMeanwhile, ErrOtherKind, ErrLink, ErrRoot, ErrOutside, ErrName,
		ErrReadOnly, ErrRights, ErrNoRoom, ErrLargeFile, ErrSpecialBits, ErrShared,
		ErrSince, ErrNoAccessList, ErrOtherRights, winacl.ErrTooLong, winacl.ErrDamaged,
	} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, fsys.ErrDisconnected) {
		return ErrEnded
	}
	var call *fsys.Error
	for _, k := range []struct{ is, says error }{
		{fileops.ErrIntoItself, ErrIntoItself}, {fileops.ErrSameFile, ErrSameFile}, {fileops.ErrSpecial, ErrSpecial},
		{fsys.ErrExist, ErrMeanwhile}, {fsys.ErrNoSpace, ErrNoRoom}, {fsys.ErrNotExist, fs.ErrNotExist},
		{fsys.ErrPermission, fs.ErrPermission}, {fsys.ErrInvalid, ErrName}, {fsys.ErrChanged, ErrChanged},
	} {
		if !errors.Is(err, k.is) {
			continue
		}
		if k.is == fsys.ErrChanged && errors.As(err, &call) && call.Op == fsys.OpRemove {
			return ErrStale
		}
		return k.says
	}
	if slices.ContainsFunc(tooLarge, func(e error) bool { return errors.Is(err, e) }) {
		return ErrLargeFile
	}
	return err
}
