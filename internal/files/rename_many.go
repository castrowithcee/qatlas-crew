package files

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// NewName is another name for the entry Path.
type NewName struct{ Path, Name string }

// Named is what became of one entry of RenameMany.
type Named struct {
	Path string // as asked for
	To   string // where it is now
	Err  error  // why it does not have the new name
}

// RefusedNames says why RenameMany has renamed nothing. It quotes the name concerned.
type RefusedNames string

func (e RefusedNames) Error() string { return string(e) }

func refuse(format string, args ...any) error { return RefusedNames(fmt.Sprintf(format, args...)) }

// ErrInterim keeps an entry that was left with the name it only had while names were swapped.
type ErrInterim string

func (e ErrInterim) Error() string { return "it has the interim name " + string(e) }

// ErrTogether keeps an entry that goes back only with the others of its change.
var ErrTogether = errors.New("it goes back only with the other names")

// renamed is one entry of a RenameMany.
type renamed struct {
	rel, name string // as asked for
	at        string // its path for the kit
}

// RenameMany gives several entries other names in their folders, also where they swap them, and replaces nothing.
// All names are checked first: an error means that nothing was renamed. Otherwise it says what became of each entry.
// Change takes all of them back together.
func (t *Tree) RenameMany(ctx context.Context, asked []NewName) ([]Named, error) {
	writes.Lock()
	defer writes.Unlock()
	t.change = nil
	a, err := t.Access(ctx, false)
	if err != nil {
		return nil, err
	}
	var out []Named
	out, t.change, err = renameMany(ctx, a, asked)
	return out, err
}

func renameMany(ctx context.Context, way reach, asked []NewName) ([]Named, *Change, error) {
	all, spec, err := toRename(ctx, way, asked)
	if err != nil {
		return nil, nil, err
	}
	journal := &fileops.Journal{}
	op := fileops.NewRenaming(fileops.RenameSpec{
		Names: spec, Journal: journal, TempPrefix: tempPrefix,
		Connect: func(context.Context, string) (fsys.FS, error) { return way, nil },
	})
	wrong, err := op.Check(ctx)
	if err != nil {
		return nil, nil, changeError(err)
	}
	if len(wrong) > 0 {
		return nil, nil, refusedName(all[wrong[0].Index].name, wrong[0].Problem)
	}
	status := finished(ctx, op.Run)
	out, change := renamedAll(ctx, way, all, status, journal)
	return out, change, nil
}

// toRename checks what Check of the kit does not, and describes the entries for it.
func toRename(ctx context.Context, way reach, asked []NewName) ([]renamed, []fileops.NewName, error) {
	all := make([]renamed, len(asked))
	spec := make([]fileops.NewName, len(asked))
	seen := map[string]bool{}
	for i, n := range asked {
		if n.Path == "" {
			return nil, nil, ErrRoot
		}
		if !usableName(n.Name, runtime.GOOS == "windows") {
			return nil, nil, refusedName(n.Name, fileops.Character)
		}
		at, err := way.Path(n.Path)
		if err != nil {
			return nil, nil, errors.Join(refuse("%q cannot be renamed: %s", path.Base(n.Path), WhyKept(err)), err)
		}
		all[i] = renamed{rel: n.Path, name: n.Name, at: at}
		was, err := way.Lstat(ctx, at)
		switch {
		case errors.Is(err, fsys.ErrNotExist):
			return nil, nil, refuse("%q is no longer there", path.Base(n.Path))
		case err != nil:
			return nil, nil, changeError(err)
		case seen[all[i].at]:
			return nil, nil, refuse("%q is selected twice", path.Base(n.Path))
		}
		seen[all[i].at] = true
		spec[i] = fileops.NewName{Path: all[i].at, Name: n.Name, Was: was}
	}
	return all, spec, apartByCase(ctx, way, all)
}

func refusedName(name string, p fileops.Problem) error {
	switch p {
	case fileops.Twice:
		return refuse("%q is used twice", name)
	case fileops.Taken:
		return refuse("%q is taken", name)
	case fileops.Empty:
		return refuse("a name is empty")
	}
	return refuse("%q is not a usable name", name)
}

// apartByCase refuses two names of a folder that differ only in case where the folder cannot hold both. The kit
// compares them exactly.
func apartByCase(ctx context.Context, files fsys.FS, all []renamed) error {
	first := map[string]string{}
	for _, r := range all {
		dir := path.Dir(r.at)
		key := dir + "\x00" + strings.ToLower(r.name)
		other, ok := first[key]
		if !ok {
			first[key] = r.name
			continue
		}
		if other != r.name && ignoresCase(ctx, files, dir) {
			return refuse("%q and %q differ only in case", other, r.name)
		}
	}
	return nil
}

// ignoresCase reports whether the folder dir finds a name in another case than its own.
func ignoresCase(ctx context.Context, files fsys.FS, dir string) bool {
	entries, err := fsys.Entries(ctx, files, dir)
	if err != nil {
		return true // unknown: refuse
	}
	for name := range entries {
		other := strings.Map(func(r rune) rune {
			if unicode.IsUpper(r) {
				return unicode.ToLower(r)
			}
			return unicode.ToUpper(r)
		}, name)
		if _, both := entries[other]; both || other == name {
			continue
		}
		_, err := files.Lstat(ctx, path.Join(dir, other))
		return !errors.Is(err, fsys.ErrNotExist)
	}
	return runtime.GOOS != "linux" // no name with a letter to try
}

// Shifted is the path p once the entries named by the keys of names have their new names there.
func Shifted(p string, names map[string]string) string {
	parts := strings.Split(p, "/")
	out := slices.Clone(parts)
	for i := range parts {
		if name, ok := names[strings.Join(parts[:i+1], "/")]; ok {
			out[i] = name
		}
	}
	return strings.Join(out, "/")
}

// renamedAll says what became of each entry and keeps those with another name for Undo.
func renamedAll(ctx context.Context, way reach, all []renamed, status jobs.Status, journal *fileops.Journal) ([]Named, *Change) {
	record, _ := journal.Last()
	now := map[string]string{} // by the path for the kit before
	for _, e := range record.Entries {
		now[e.From] = e.Path
	}
	names := map[string]string{} // by the path as asked for
	for _, r := range all {
		if to, ok := now[r.at]; ok {
			names[r.rel] = path.Base(to)
		}
	}
	out := make([]Named, len(all))
	change := &step{record: record, journal: journal, elevated: elevated(way)}
	for i, r := range all {
		out[i] = Named{Path: r.rel, To: Shifted(r.rel, names)}
		has := path.Base(out[i].To)
		switch {
		case has == r.name:
		case has != path.Base(r.rel):
			out[i].Err = ErrInterim(has)
		default:
			out[i].Err = whyUnnamed(r.at, status)
		}
		if _, ok := now[r.at]; ok {
			change.member(ctx, way, now[r.at], r.rel, out[i].To)
		}
	}
	if len(change.many) == 0 {
		return out, nil
	}
	return out, &Change{steps: []*step{change}}
}

func whyUnnamed(at string, status jobs.Status) error {
	for _, f := range status.Failures {
		if f.Path == at {
			return undoError(f.Err, true)
		}
	}
	if status.Err != nil {
		return undoError(status.Err, true)
	}
	return ErrUnfinished
}

// member keeps for Undo the entry at, which the client knew as from and now as to.
func (s *step) member(ctx context.Context, way reach, at, from, to string) {
	mark, err := way.mark(ctx, at)
	if err != nil {
		return
	}
	rel, was := way.rel(at), ""
	for _, e := range s.record.Entries {
		if e.Path == at {
			was = path.Join(path.Dir(rel), path.Base(e.From))
		}
	}
	s.many = append(s.many, &step{from: from, to: to, was: was, is: rel, mark: mark})
}

// undoMany takes back all names of s as one, and reports whether that is done with. It changes nothing if one of the
// entries cannot go back, or with err, which says why there is no way.
func undoMany(ctx context.Context, way reach, s *step, err error) ([]Undone, bool) {
	why := make([]error, len(s.many))
	if err != nil {
		out := make([]Undone, len(s.many))
		for i, m := range s.many {
			out[i] = Undone{Path: m.to, Err: err}
		}
		return out, false
	}
	for i, m := range s.many {
		why[i] = asLeft(ctx, way, m)
	}
	if !slices.ContainsFunc(why, func(e error) bool { return e != nil }) {
		ctx, stop := context.WithTimeout(ctx, undoTime)
		defer stop()
		status := finished(ctx, fileops.NewUndo(fileops.UndoSpec{
			Record: s.record, Journal: s.journal, TempPrefix: tempPrefix,
			Connect: func(context.Context, string) (fsys.FS, error) { return way, nil },
		}).Run)
		if status.State != jobs.Done {
			whyNotBack(ctx, way, s, status, why)
		}
	}
	return undoneMany(ctx, way, s, why)
}

// whyNotBack puts the failures of the kit at the members they are about.
func whyNotBack(ctx context.Context, way reach, s *step, status jobs.Status, why []error) {
	for _, f := range status.Failures {
		var interim *fileops.InterimError
		now, err := way.mark(ctx, f.Path)
		for i, m := range s.many {
			switch {
			case errors.As(f.Err, &interim) && err == nil && now.same(m.mark):
				why[i] = ErrInterim(path.Base(f.Path))
			case f.Path == path.Join(way.top(), m.is) || f.Path == path.Join(way.top(), m.was):
				why[i] = undoError(f.Err, f.Path == path.Join(way.top(), m.is))
			}
		}
	}
}

// undoneMany says what became of each member. One is back once it has its old place again.
func undoneMany(ctx context.Context, way reach, s *step, why []error) ([]Undone, bool) {
	out := make([]Undone, len(s.many))
	back := 0
	for i, m := range s.many {
		out[i] = Undone{Path: m.to, To: m.from}
		if why[i] == nil && m.back(ctx, way) {
			back++
			continue
		}
		out[i].To = ""
		out[i].Err = cmp.Or(why[i], ErrTogether)
	}
	// shortcut: after a run that stopped halfway the rest is not offered again.
	return out, back > 0
}

// back reports whether the entry of s has its old place again.
func (s *step) back(ctx context.Context, way reach) bool {
	at, err := way.Path(s.from)
	if err != nil {
		return false
	}
	now, err := way.mark(ctx, at)
	return err == nil && now.same(s.mark)
}
