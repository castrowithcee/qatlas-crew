package files

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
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
	all, spec, err := t.toRename(ctx, a, asked)
	if err != nil {
		return nil, err
	}
	journal := &fileops.Journal{}
	op := fileops.NewRenaming(fileops.RenameSpec{
		Names: spec, Journal: journal, TempPrefix: tempPrefix,
		Connect: func(context.Context, string) (fsys.FS, error) { return a, nil },
	})
	wrong, err := op.Check(ctx)
	if err != nil {
		return nil, changeError(err)
	}
	if len(wrong) > 0 {
		return nil, refusedName(all[wrong[0].Index].name, wrong[0].Problem)
	}
	status := finished(ctx, op.Run)
	record, _ := journal.Last()
	return t.renamedAll(a, all, record, status, journal), nil
}

// toRename checks what Check of the kit does not, and describes the entries for it.
func (t *Tree) toRename(ctx context.Context, a *Access, asked []NewName) ([]renamed, []fileops.NewName, error) {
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
		rel, err := t.unlinked(n.Path)
		if err != nil {
			return nil, nil, refuse("%q cannot be renamed: %s", path.Base(n.Path), WhyKept(err))
		}
		all[i] = renamed{rel: n.Path, name: n.Name, at: path.Join(a.root, rel)}
		was, err := a.Lstat(ctx, all[i].at)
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
	return all, spec, t.apartByCase(a, all)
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
func (t *Tree) apartByCase(a *Access, all []renamed) error {
	first := map[string]string{}
	for _, r := range all {
		dir := path.Dir(r.at)
		key := dir + "\x00" + strings.ToLower(r.name)
		other, ok := first[key]
		if !ok {
			first[key] = r.name
			continue
		}
		if other != r.name && t.ignoresCase(strings.TrimPrefix(r.at, a.root+"/")) {
			return refuse("%q and %q differ only in case", other, r.name)
		}
	}
	return nil
}

// ignoresCase reports whether the folder of the entry rel finds a name in another case than its own.
func (t *Tree) ignoresCase(rel string) bool {
	dir := path.Dir(rel)
	entries, err := fs.ReadDir(t.root.FS(), dir)
	if err != nil {
		return true // unknown: refuse
	}
	for _, e := range entries {
		other := strings.Map(func(r rune) rune {
			if unicode.IsUpper(r) {
				return unicode.ToLower(r)
			}
			return unicode.ToUpper(r)
		}, e.Name())
		if other == e.Name() || t.hasEntry(dir, other) {
			continue
		}
		info, err := t.root.Lstat(path.Join(dir, e.Name()))
		if err != nil {
			return true
		}
		there, err := t.root.Lstat(path.Join(dir, other))
		return err == nil && os.SameFile(info, there)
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
func (t *Tree) renamedAll(a *Access, all []renamed, record fileops.Record, status jobs.Status,
	journal *fileops.Journal,
) []Named {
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
	change := &step{record: record, journal: journal}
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
			t.member(a, change, now[r.at], r.rel, out[i].To)
		}
	}
	if len(change.many) > 0 {
		t.change = &Change{steps: []*step{change}}
	}
	return out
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
	return errUnfinished
}

// member keeps for Undo the entry at, which the client knew as from and now as to.
func (t *Tree) member(a *Access, change *step, at, from, to string) {
	rel := strings.TrimPrefix(at, a.root+"/")
	info, err := t.root.Lstat(rel)
	if err != nil {
		return
	}
	var was string
	for _, e := range change.record.Entries {
		if e.Path == at {
			was = path.Join(path.Dir(rel), path.Base(e.From))
		}
	}
	change.many = append(change.many, &step{from: from, to: to, was: was, is: rel, info: info})
}

// undoMany takes back all names of s as one. It changes nothing if one of the entries cannot go back.
func (t *Tree) undoMany(ctx context.Context, c *Change, s *step) []Undone {
	why := make([]error, len(s.many))
	for i, m := range s.many {
		why[i] = t.asLeft(m)
	}
	a, err := t.Access(ctx, false)
	if err == nil && !slices.ContainsFunc(why, func(e error) bool { return e != nil }) {
		ctx, stop := context.WithTimeout(ctx, undoTime)
		defer stop()
		status := finished(ctx, fileops.NewUndo(fileops.UndoSpec{
			Record: s.record, Journal: s.journal, TempPrefix: tempPrefix,
			Connect: func(context.Context, string) (fsys.FS, error) { return a, nil },
		}).Run)
		if status.State != jobs.Done {
			t.whyNotBack(a, s, status, why)
		}
	}
	return t.undoneMany(c, s, why, err)
}

// whyNotBack puts the failures of the kit at the members they are about.
func (t *Tree) whyNotBack(a *Access, s *step, status jobs.Status, why []error) {
	for _, f := range status.Failures {
		var interim *fileops.InterimError
		info, err := t.root.Lstat(strings.TrimPrefix(f.Path, a.root+"/"))
		for i, m := range s.many {
			switch {
			case errors.As(f.Err, &interim) && err == nil && os.SameFile(info, m.info):
				why[i] = ErrInterim(path.Base(f.Path))
			case f.Path == path.Join(a.root, m.is) || f.Path == path.Join(a.root, m.was):
				why[i] = undoError(f.Err, f.Path == path.Join(a.root, m.is))
			}
		}
	}
}

// undoneMany says what became of each member. One is back once it has its old place again.
func (t *Tree) undoneMany(c *Change, s *step, why []error, err error) []Undone {
	out := make([]Undone, len(s.many))
	back := 0
	for i, m := range s.many {
		out[i] = Undone{Path: m.to, To: m.from}
		if info, e := t.root.Lstat(m.from); e == nil && why[i] == nil && err == nil && os.SameFile(info, m.info) {
			back++
			continue
		}
		out[i].To = ""
		out[i].Err = cmp.Or(why[i], err, ErrTogether)
	}
	// shortcut: after a run that stopped halfway the rest is not offered again.
	if back > 0 {
		c.steps = nil
	}
	return out
}
