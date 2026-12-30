package files

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// ElevatedFolder is Tree for what takes more rights, with the same rules. What it puts into the trash goes into that of
// root.
type ElevatedFolder struct {
	service *Elevated
	way     *ElevatedAccess
	change  *Change
}

// Folder returns the folder dir, an absolute path.
func (e *Elevated) Folder(ctx context.Context, dir string) (*ElevatedFolder, error) {
	way, err := e.Access(ctx, dir, false)
	if err != nil {
		return nil, err
	}
	return &ElevatedFolder{service: e, way: way}, nil
}

// Change is Tree.Change.
func (f *ElevatedFolder) Change() *Change { return f.change }

// List is Tree.List.
func (f *ElevatedFolder) List(ctx context.Context, rel string) (entries []Entry, more bool, err error) {
	at, err := f.way.folder(rel)
	if err != nil {
		return nil, false, err
	}
	all, err := f.way.List(ctx, at)
	if err != nil {
		return nil, false, elevatedError(err)
	}
	defer func() { _ = all.Close() }()
	for {
		part, err := all.Next(ctx)
		for _, info := range part {
			if len(entries) == maxEntries {
				return entries, true, nil
			}
			entries = append(entries, f.entry(at, info))
		}
		if errors.Is(err, io.EOF) {
			sortEntries(entries)
			return entries, false, nil
		}
		if err != nil {
			return nil, false, elevatedError(err)
		}
	}
}

func (f *ElevatedFolder) entry(dir string, info fsys.Info) Entry {
	e := Entry{Name: info.Name, Kind: kindOf(info.Mode), Modified: info.ModTime, Hidden: strings.HasPrefix(info.Name, ".")}
	if info.UID != os.Geteuid() {
		e.Owner = userName(info.UID)
	}
	switch {
	case e.Kind == KindFile:
		e.Size = info.Size
	case e.Kind == KindLink:
		e.Target = strings.ToValidUTF8(info.Link, "\uFFFD")
		_, err := f.way.folder(f.way.rel(path.Join(dir, info.Name)))
		e.OpenDir = err == nil
	}
	if !utf8.ValidString(info.Name) {
		e.Name, e.Broken, e.OpenDir = strings.ToValidUTF8(info.Name, "\uFFFD"), true, false
	}
	return e
}

// elevatedError is an error of the kit in the words of this package.
func elevatedError(err error) error {
	if errors.Is(err, context.Canceled) {
		return ErrUnfinished
	}
	return serviceError(changeError(err))
}

// Create is Tree.Create.
func (f *ElevatedFolder) Create(ctx context.Context, rel string, dir bool) (revision string, err error) {
	name, err := checkNew(rel)
	if err != nil {
		return "", err
	}
	writes.Lock()
	defer writes.Unlock()
	if f.change, err = create(ctx, f.way, name, dir); err != nil || dir {
		return "", elevatedError(err)
	}
	return hashOf(nil), nil
}

// Rename is Tree.Rename.
func (f *ElevatedFolder) Rename(ctx context.Context, rel, newName string) (string, error) {
	if rel == "" {
		return "", ErrRoot
	}
	from, err := Check(rel)
	if err != nil {
		return "", err
	}
	if !usableName(newName, runtime.GOOS == "windows") {
		return "", ErrName
	}
	writes.Lock()
	defer writes.Unlock()
	to := path.Join(path.Dir(from), newName)
	if to == from {
		return to, nil
	}
	if f.change, err = rename(ctx, f.way, from, to); err != nil {
		return "", elevatedError(err)
	}
	return to, nil
}

// RenameMany is Tree.RenameMany.
func (f *ElevatedFolder) RenameMany(ctx context.Context, asked []NewName) (out []Named, err error) {
	writes.Lock()
	defer writes.Unlock()
	out, f.change, err = renameMany(ctx, f.way, asked)
	return out, elevatedError(err)
}

// Trash is Tree.Trash.
func (f *ElevatedFolder) Trash(ctx context.Context, paths []string) (out []Outcome) {
	writes.Lock()
	defer writes.Unlock()
	way, err := f.service.Access(ctx, f.way.top(), true)
	if err != nil {
		return failed(paths, err)
	}
	out, f.change = binAll(ctx, way, paths)
	return out
}

// whole says of each of paths where it is for the kit, or why it cannot be found, and which other one takes it along:
// the index of that, else -1.
func (f *ElevatedFolder) whole(paths []string) (at []string, out []Outcome, by []int) {
	at, out, by = make([]string, len(paths)), failed(paths, nil), make([]int, len(paths))
	first := map[string]int{}
	for i, p := range paths {
		by[i] = -1
		if at[i], out[i].Err = f.way.Path(p); out[i].Err != nil {
			continue
		}
		if there, twice := first[at[i]]; twice {
			by[i] = there
		} else {
			first[at[i]] = i
		}
	}
	for i := range paths {
		if out[i].Err != nil {
			continue
		}
		for dir := path.Dir(at[i]); dir != "/"; dir = path.Dir(dir) {
			if above, there := first[dir]; there {
				by[i] = above // the last one found is the outermost
			}
		}
	}
	return at, out, by
}

// along gives those that another one took along its outcome.
func along(at []string, out []Outcome, by []int) {
	for i, b := range by {
		if b < 0 {
			continue
		}
		out[i].Err = out[b].Err
		if out[b].To != "" {
			out[i].To = out[b].To + at[i][len(at[b]):]
		}
	}
}

// RemoveMany is Tree.RemoveMany.
func (f *ElevatedFolder) RemoveMany(ctx context.Context, paths []string, all bool) []Outcome {
	at, out, by := f.whole(paths)
	order := make([]int, len(paths))
	for i := range order {
		order[i] = i
	}
	if !all { // a folder may be empty after what is in it
		slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(depth(at[b]), depth(at[a])) })
	}
	for _, i := range order {
		if out[i].Err == nil && (by[i] < 0 || !all && at[by[i]] != at[i]) {
			out[i].Err = f.remove(ctx, at[i], all)
		}
	}
	for i, b := range by {
		if b >= 0 && (all || at[b] == at[i]) {
			out[i].Err = out[b].Err
		}
	}
	return out
}

func (f *ElevatedFolder) remove(ctx context.Context, at string, all bool) error {
	writes.Lock()
	defer writes.Unlock()
	if err := ctx.Err(); err != nil {
		return ErrUnfinished
	}
	if all {
		return elevatedError(f.way.erase(ctx, at))
	}
	err := f.way.Remove(ctx, at)
	if errors.Is(err, fsys.ErrNotEmpty) {
		return ErrNotEmpty
	}
	return elevatedError(err)
}

// Move is Tree.Move. before is what the same action has done already: nothing of it is replaced.
func (f *ElevatedFolder) Move(ctx context.Context, paths []string, into string, replace bool, before *Change) ([]Outcome, error) {
	folder, err := f.way.folder(into)
	if err != nil {
		return nil, err
	}
	fresh := map[string]bool{}
	if before != nil {
		for _, s := range before.steps {
			fresh[path.Join(f.way.top(), s.is)] = true
		}
	}
	at, out, by := f.whole(paths)
	for i := range paths {
		if out[i].Err != nil || by[i] >= 0 {
			continue
		}
		to := path.Join(folder, path.Base(at[i]))
		if out[i].Err = f.move(ctx, at[i], to, replace, fresh); out[i].Err == nil || errors.Is(out[i].Err, ErrLeft) {
			out[i].To = path.Join(into, path.Base(to))
			fresh[to] = true
		}
	}
	along(at, out, by)
	return out, nil
}

// move moves the entry at from to the path to. The caller has found both.
func (f *ElevatedFolder) move(ctx context.Context, from, to string, replace bool, fresh map[string]bool) error {
	if from == to {
		return nil
	}
	if under(path.Dir(to), from) {
		return ErrInside
	}
	writes.Lock()
	defer writes.Unlock()
	if ctx.Err() != nil {
		return ErrUnfinished
	}
	_, err := f.way.Lstat(ctx, to)
	taken := err == nil
	switch {
	case taken && fresh[to]:
		return ErrTwice
	case taken && replace && under(from, to):
		return ErrHolds
	case taken && !replace:
		return ErrExists
	case taken:
		err = f.replace(ctx, from, to)
	case errors.Is(err, fsys.ErrNotExist):
		err = f.carry(ctx, from, to)
	}
	if err != nil && !errors.Is(err, ErrLeft) {
		return elevatedError(err)
	}
	f.change = f.change.moved(context.WithoutCancel(ctx), f.way,
		&step{from: f.way.rel(from), to: f.way.rel(to), was: f.way.rel(from), replaced: taken})
	return err
}

func (f *ElevatedFolder) carry(ctx context.Context, from, to string) error {
	err := f.way.Rename(ctx, from, to)
	if errors.Is(err, fsys.ErrUnsupported) {
		return ErrApart
	}
	return elevatedError(err)
}

// replace is Tree.replaceEntry.
func (f *ElevatedFolder) replace(ctx context.Context, from, to string) error {
	aside := path.Join(path.Dir(to), ".qcrew-replaced-"+rand.Text())
	if err := f.way.Rename(ctx, to, aside); err != nil {
		return err
	}
	if err := f.carry(ctx, from, to); err != nil {
		if f.way.Rename(context.WithoutCancel(ctx), aside, to) != nil {
			return fmt.Errorf("%w; %w as %s", err, ErrAside, path.Base(aside))
		}
		return err
	}
	if err := f.way.erase(ctx, aside); err != nil {
		return fmt.Errorf("%w and is kept as %s", ErrLeft, path.Base(aside))
	}
	return nil
}

// Undo is Tree.Undo below the folder dir for a change that took more rights. Entries that took none go back
// without.
func (e *Elevated) Undo(ctx context.Context, dir string, c *Change, remove bool) []Undone {
	var own *Tree
	defer func() {
		if own != nil {
			_ = own.Close()
		}
	}()
	return c.undo(ctx, remove, func(s *step) (reach, error) {
		if s.elevated {
			a, err := e.Access(ctx, dir, s.trashed())
			if err != nil {
				return nil, undoError(err, false)
			}
			return &erasing{ElevatedAccess: a}, nil
		}
		if own == nil {
			t, err := Open(dir)
			if err != nil {
				return nil, undoError(err, true)
			}
			own = t
		}
		return own.Access(ctx, s.trashed())
	})
}

// GuardUndo is Guard for Undo.
func (e *Elevated) GuardUndo(ctx context.Context, dir string, c *Change, remove bool) error {
	var ways []Way
	for _, s := range c.steps {
		if !s.elevated {
			continue
		}
		for _, one := range append([]*step{s}, s.many...) {
			if one.is != "" {
				ways = append(ways, Way{Path: path.Join(dir, one.is), Deep: remove || s.transfer != nil})
			}
			if one.was != "" {
				ways = append(ways, Way{Path: path.Join(dir, one.was)})
			}
		}
	}
	return e.Guard(ctx, ways...)
}
