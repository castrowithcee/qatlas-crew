package transfer

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// maxEntries and maxText bound what a source can make this client keep.
	maxEntries = 1_000_000
	maxText    = 256 << 20
	maxSize    = 1 << 60 // of a file
)

// key names an entry of the source: the item it belongs to and the path below that.
type key struct {
	item int
	path string
}

// item is one of the paths of an order.
type item struct {
	path    string
	name    string // at the target
	replace bool
	skip    bool
}

type job struct {
	Job    // guarded by Manager.mu
	m      *Manager
	stop   context.CancelFunc
	answer chan Choice
	asked  Order // as given to Start, for a Retry that starts over
	// dropped is set by Drop, guarded by Manager.mu.
	dropped bool
	// rest is the job of a machine that a WorkWithin goes on with, "" for a new one.
	rest string

	// The rest belongs to the goroutine that runs the job, unless noted. It lasts from one try to the next.
	below  []string // paths that others of the order may take along, nil once that is settled
	items  []item   // nil until the names are settled
	done   map[key]bool
	moves  map[key]api.TransferMoved // of what is done, for a move
	former map[key]string            // copies that a move may have to make again, see api.TransferOutcome
	made   []folder                  // those that still get their time and rights
	broken map[key]bool              // folders that lack something after this try, guarded by Manager.mu
	tried  bool                      // entries may be there from an earlier try
	source api.FilesAt               // as the first answer has settled it
	target api.FilesAt
}

// change changes how the job stands and tells the user interface.
func (j *job) change(fn func()) {
	j.m.mu.Lock()
	defer j.m.mu.Unlock()
	fn()
	j.m.poke()
}

// progress is change for what comes many times a second.
func (j *job) progress(fn func()) {
	j.m.mu.Lock()
	defer j.m.mu.Unlock()
	fn()
	if time.Since(j.m.woke) >= wakeEvery {
		j.m.poke()
	}
}

func (j *job) problem(e *entry, reason string) {
	p := Problem{Path: path.Join(j.items[e.Index].path, e.Path), Reason: reason, LeftOut: e.Kind == api.FileKindOther}
	j.progress(func() {
		if j.Trouble++; len(j.Problems) < maxProblems {
			j.Problems = append(j.Problems, p)
		}
		if !p.LeftOut {
			j.lacks(e)
		}
	})
}

// lacks notes that the folders above e, or e itself, are not complete.
func (j *job) lacks(e *entry) {
	for at := e.Path; ; at = at[:max(strings.LastIndexByte(at, '/'), 0)] {
		j.broken[key{e.Index, at}] = true
		if at == "" {
			return
		}
	}
}

// uncovered sorts out the paths below other ones, which go with those unless a link lies between them.
func uncovered(paths []string) (tops, below []string) {
	all, taken := map[string]bool{}, map[string]bool{}
	for _, p := range paths {
		all[p] = true
	}
	for _, p := range paths {
		if taken[p] {
			continue
		}
		taken[p] = true
		covered := false
		for dir := path.Dir(p); !covered && dir != "." && dir != "/"; dir = path.Dir(dir) {
			covered = all[dir]
		}
		if covered {
			below = append(below, p)
		} else {
			tops = append(tops, p)
		}
	}
	return tops, below
}

// separate adds those of below to the order that do not go with the path above them: something between the two is a
// link or cannot be looked at.
func (j *job) separate(ctx context.Context, from *link) error {
	if len(j.below) == 0 {
		return nil
	}
	chosen := map[string]bool{}
	for _, p := range slices.Concat(j.Order.Paths, j.below) {
		chosen[p] = true
	}
	between := map[string][]string{} // for each path the folders up to the next one chosen
	asked := map[string]bool{}
	for _, p := range j.below {
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			between[p] = append(between[p], dir)
			asked[dir] = true
			if chosen[dir] {
				break
			}
		}
	}
	folders, err := j.realFolders(ctx, from, slices.Sorted(maps.Keys(asked)))
	if err != nil {
		return err
	}
	alone := slices.DeleteFunc(j.below, func(p string) bool {
		return !slices.ContainsFunc(between[p], func(dir string) bool { return !folders[dir] })
	})
	j.below = nil
	// A move removes the last original first, so what is behind a link comes after the link.
	slices.SortStableFunc(alone, func(a, b string) int { return cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")) })
	j.change(func() { j.Order.Paths = slices.Concat(j.Order.Paths, alone) })
	return nil
}

// realFolders tells which of paths are folders at the source and not links to one.
func (j *job) realFolders(ctx context.Context, from *link, paths []string) (map[string]bool, error) {
	at := api.FilesAt{Space: j.Order.From.At.Space, Root: j.Order.From.At.Root}
	in := map[string][]string{}
	for _, p := range paths {
		in[path.Dir(p)] = append(in[path.Dir(p)], path.Base(p))
	}
	out := map[string]bool{}
	for dir, names := range in {
		for part := range slices.Chunk(names, api.MaxTransferEntries) {
			ask := api.TransferCheck{FilesAt: at, Names: part}
			if dir != "." {
				ask.Path = dir
			}
			got, err := from.Check(ctx, ask)
			if _, only := refused(err); only || errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrNotFound) {
				continue // the list says why
			}
			if err == nil && len(got.Names) != len(part) {
				err = errAnswer
			}
			if err != nil {
				return nil, blame(j.Order.From, err)
			}
			for i, n := range got.Names {
				out[path.Join(dir, part[i])] = n.Kind == api.FileKindDir
			}
		}
	}
	return out, nil
}

// ends are the two connections of a job.
type ends struct{ from, to *link }

func (j *job) join(ctx context.Context) (e ends, leave func(), err error) {
	if e.from, err = j.m.join(ctx, j.Order.From); err != nil {
		return e, nil, err
	}
	if e.to, err = j.m.join(ctx, j.Order.To); err != nil {
		j.m.leave(j.Order.From, e.from)
		return e, nil, err
	}
	return e, func() {
		j.m.leave(j.Order.From, e.from)
		j.m.leave(j.Order.To, e.to)
	}, nil
}

// blame says which machine an error is from.
func blame(p Place, err error) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return err
	}
	return &Error{Machine: p.Machine, Name: p.Name, Err: err}
}

func (j *job) run(ctx context.Context) error {
	if len(j.Order.Paths) == 0 {
		return errEmpty
	}
	switch {
	case j.Order.Work.stays():
		return j.remote(ctx)
	case j.Order.Work == WorkZip:
		return j.zip(ctx)
	case j.Order.Work == WorkWithin:
		return j.alone(ctx)
	}
	return j.copies(ctx)
}

func (j *job) copies(ctx context.Context) error {
	e, leave, err := j.join(ctx)
	if err != nil {
		return err
	}
	defer func() { leave() }()
	if j.items == nil {
		if err := j.separate(ctx, e.from); err != nil {
			return err
		}
		names, taken, err := j.check(ctx, e.to)
		if err != nil {
			return err
		}
		choice := Skip
		if len(taken) > 0 {
			// Nobody knows how long an answer takes.
			leave()
			leave = func() {}
			if choice, err = j.ask(ctx, taken); err != nil {
				return err
			}
			var again func()
			if e, again, err = j.join(ctx); err != nil {
				return err
			}
			leave = again
		}
		if err := j.settle(ctx, e.to, names, choice); err != nil {
			return err
		}
	}
	entries, err := j.list(ctx, e.from)
	if err != nil {
		return err
	}
	j.change(func() { j.State = Copying })
	defer func() { j.tried = true }()
	if err := j.copy(ctx, e, entries); err != nil || !j.Order.Move {
		return err
	}
	return j.finish(ctx, e.to, entries)
}

// check asks which names are taken. The names it returns have the Free ones for all.
func (j *job) check(ctx context.Context, to *link) (names []api.TransferName, taken []Taken, err error) {
	j.target = j.Order.To.At
	for part := range slices.Chunk(j.Order.Paths, api.MaxTransferEntries) {
		ask := api.TransferCheck{FilesAt: j.target}
		for _, p := range part {
			ask.Names = append(ask.Names, path.Base(p))
		}
		got, err := to.Check(ctx, ask)
		if err == nil && len(got.Names) != len(part) {
			err = errAnswer
		}
		if err != nil {
			return nil, nil, blame(j.Order.To, err)
		}
		// The folder of a space may be another one later.
		j.target = api.FilesAt{Root: got.Root, Path: j.target.Path}
		names = append(names, got.Names...)
	}
	for i, first := range j.firsts() {
		if first && names[i].Kind != "" {
			taken = append(taken, Taken{Name: path.Base(j.Order.Paths[i]), Kind: names[i].Kind})
		}
	}
	return names, taken, nil
}

// firsts tells for each path whether no earlier one has the same name, also where case does not count. The others
// always get a name of their own.
func (j *job) firsts() []bool {
	seen := map[string]bool{}
	out := make([]bool, len(j.Order.Paths))
	for i, p := range j.Order.Paths {
		name := strings.ToLower(path.Base(p))
		out[i], seen[name] = !seen[name], true
	}
	return out
}

func (j *job) ask(ctx context.Context, taken []Taken) (Choice, error) {
	j.change(func() { j.State, j.Taken = Asking, taken })
	select {
	case c := <-j.answer:
		return c, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// settle gives each path its name at the target. Only names that the user was asked about are replaced.
func (j *job) settle(ctx context.Context, to *link, names []api.TransferName, choice Choice) error {
	fresh := names
	if choice == KeepBoth { // some time has passed
		var err error
		if fresh, _, err = j.check(ctx, to); err != nil {
			return err
		}
	}
	firsts := j.firsts()
	items := make([]item, len(j.Order.Paths))
	for i, p := range j.Order.Paths {
		items[i] = item{path: p, name: path.Base(p)}
		asked := names[i].Kind != ""
		switch {
		case !firsts[i] || asked && choice == KeepBoth:
			items[i].name = cmp.Or(fresh[i].Free, items[i].name)
		case asked:
			items[i].replace, items[i].skip = choice == Replace, choice == Skip
		}
	}
	j.items = items
	var kept []string
	for _, it := range items {
		if !it.skip {
			kept = append(kept, it.name)
		}
	}
	j.change(func() { j.Names = kept })
	return nil
}

// entry is what is to be copied.
type entry struct {
	api.TransferEntry
	// twin says that an earlier entry differs only in case. Where that does not count, this one must not replace it.
	twin    bool
	counted int64 // bytes, guarded by Manager.mu
}

func (e *entry) key() key { return key{e.Index, e.Path} }

// list reads everything there is to copy before anything is written: a folder may be copied into itself.
func (j *job) list(ctx context.Context, from *link) ([]*entry, error) {
	at := j.source
	if at == (api.FilesAt{}) {
		at = api.FilesAt{Space: j.Order.From.At.Space, Root: j.Order.From.At.Root}
	}
	var asked []int // of the items
	for i, it := range j.items {
		if !it.skip {
			asked = append(asked, i)
		}
	}
	l := listing{lower: map[key]bool{}}
	for part := range slices.Chunk(asked, api.MaxTransferEntries) {
		ask := api.TransferList{FilesAt: at}
		for _, i := range part {
			ask.Paths = append(ask.Paths, j.items[i].path)
		}
		for more := true; more; more = len(ask.Cursor) > 0 {
			got, err := from.List(ctx, ask)
			if err == nil {
				err = l.add(part, got)
			}
			if err != nil {
				return nil, blame(j.Order.From, err)
			}
			at = api.FilesAt{Root: got.Root}
			ask.FilesAt, ask.Cursor = at, got.Cursor
			j.progress(func() { j.Entries, j.Bytes = len(l.all), l.bytes })
		}
	}
	j.source = at
	return l.all, nil
}

// listing collects what a source says it has.
type listing struct {
	all   []*entry
	bytes int64
	text  int
	lower map[key]bool // see entry.twin
}

// add takes a part of the list, whose entries belong to the items part.
func (l *listing) add(part []int, got api.TransferListed) error {
	if len(got.Entries) == 0 && len(got.Cursor) > 0 {
		return errAnswer
	}
	for _, e := range got.Entries {
		if e.Index < 0 || e.Index >= len(part) || e.Size < 0 || e.Size > maxSize {
			return errAnswer
		}
		if l.text += len(e.Path) + len(e.Target) + len(e.Revision); len(l.all) >= maxEntries || l.text > maxText {
			return ErrTooMuch
		}
		if e.Kind != api.FileKindFile {
			e.Size = 0
		}
		e.Index = part[e.Index]
		lower := key{e.Index, strings.ToLower(e.Path)}
		l.all = append(l.all, &entry{TransferEntry: e, twin: l.lower[lower]})
		l.lower[lower] = true
		l.bytes += e.Size
	}
	return nil
}

// refused reports whether err is about one request only: the other side has answered, and may answer others.
func refused(err error) (string, bool) {
	var e *proto.Error
	if errors.As(err, &e) && e.Code != api.CodeStopping {
		return cmp.Or(e.Message, e.Code), true
	}
	return "", false
}

// code is the error code of a machine, "" without one.
func code(err error) string {
	var e *proto.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
