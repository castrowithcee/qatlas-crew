package files

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

var (
	// ErrInside refuses to move a folder into itself.
	ErrInside = errors.New("a folder cannot be moved into itself")
	// ErrHolds refuses to replace a folder that holds what is moved.
	ErrHolds = errors.New("it would replace the folder that holds it")
	// ErrTwice refuses to replace what the same call has just moved there.
	ErrTwice = errors.New("another entry of that name has just been moved there")
	// ErrLeft says that an entry was moved, but what it replaced is not gone completely.
	ErrLeft = errors.New("moved, but the replaced entry could not be removed")
	// ErrApart says that an entry lies on another file system than the folder, where it needs more than a new name:
	// it has to be copied, see HandOver.
	ErrApart = errors.New("the folder is on another file system")
	// ErrAside says that a failed replacement could not give the old entry its name back.
	ErrAside = errors.New("what was there is kept")
)

// Outcome is what became of one entry of Move or RemoveMany.
type Outcome struct {
	Path string // as asked for
	To   string // path of the entry now, only of a moved one
	Err  error  // why it failed; with ErrLeft it was moved all the same
}

// Move moves the entries paths into the folder into and says what became of each, in the order asked for. One
// that fails does not stop the others. What has the name already is replaced only with replace, else ErrExists;
// a folder is replaced as a whole. An entry below another one of paths goes with that one, unless a link lies between
// them: then it moves by itself.
func (t *Tree) Move(paths []string, into string, replace bool) ([]Outcome, error) {
	folder, err := Check(into)
	if err != nil {
		return nil, err
	}
	info, err := t.root.Stat(folder)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrKind
	}
	out, covered, order := t.selection(paths)
	t.change = nil
	var kit reach // without it, only the undo is missing
	if a, err := t.Access(context.Background(), false); err == nil {
		kit = a
	}
	var moved []fs.FileInfo // what this call has put into the folder
	for _, i := range order {
		out[i].To, out[i].Err = t.moveInto(kit, out[i].Path, folder, info, replace, &moved)
	}
	for i, by := range covered {
		if by >= 0 {
			out[i].Err = out[by].Err
			if out[by].To != "" {
				out[i].To = out[by].To + strings.TrimPrefix(out[i].Path, out[by].Path)
			}
		}
	}
	return out, nil
}

// RemoveMany is Remove for each of paths. With all, an entry below another one of paths goes with that one
// as with Move; without, the deeper entries go first, so that a folder they leave empty can be removed.
func (t *Tree) RemoveMany(paths []string, all bool) []Outcome {
	out, covered, order := t.selection(paths)
	if !all {
		order = order[:0]
		for i := range out {
			order = append(order, i)
		}
		slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(depth(out[b].Path), depth(out[a].Path)) })
		covered = nil
	}
	for _, i := range order {
		out[i].Err = t.Remove(out[i].Path, all)
	}
	for i, by := range covered {
		if by >= 0 {
			out[i].Err = out[by].Err
		}
	}
	return out
}

func depth(p string) int { return strings.Count(p, "/") }

// selection is the start of the outcomes. covered has for each path the index of the outermost other one that
// takes it along or names the same entry earlier, else -1. order has the indexes of those with -1. What is reached
// through a link of paths comes first there, as its path ends with the link.
func (t *Tree) selection(paths []string) (out []Outcome, covered, order []int) {
	at := make(map[string]int, len(paths))
	for i, p := range paths {
		if _, there := at[p]; !there && p != "" {
			if _, err := Check(p); err == nil {
				at[p] = i
			}
		}
	}
	out, covered = make([]Outcome, len(paths)), make([]int, len(paths))
	folders := map[string]bool{}
	linked := make([]int, len(paths)) // the depth of those reached through a link of paths, else 0
	for i, p := range paths {
		out[i].Path, covered[i] = p, -1
		first, valid := at[p]
		if valid && first != i {
			covered[i] = first
		} else if valid {
			by, link := t.holder(p, at, folders)
			if covered[i] = by; link {
				linked[i] = depth(p)
			}
		}
		if covered[i] < 0 {
			order = append(order, i)
		}
	}
	for i, by := range covered { // of the same entry named twice
		if by >= 0 && covered[by] >= 0 {
			covered[i] = covered[by]
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(linked[b], linked[a]) })
	return out, covered, order
}

// holder returns the index in at of the outermost entry that takes p along, -1 for none, and whether p is reached
// through a link that is in at or lies below an entry in at. folders keeps which paths are real folders.
func (t *Tree) holder(p string, at map[string]int, folders map[string]bool) (by int, linked bool) {
	by = -1
	through := false
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		real, known := folders[dir]
		if !known {
			info, err := t.root.Lstat(dir)
			real = err == nil && info.IsDir()
			folders[dir] = real
		}
		through = through || !real
		if i, there := at[dir]; there && through {
			linked = true
		} else if there {
			by = i // the last one found is the outermost
		}
	}
	return by, linked
}

// moveInto moves rel into folder, which dest describes, and returns its path then.
func (t *Tree) moveInto(kit reach, rel, folder string, dest fs.FileInfo, replace bool, moved *[]fs.FileInfo) (string, error) {
	if rel == "" {
		return "", ErrRoot
	}
	from, err := Check(rel)
	if err != nil {
		return "", err
	}
	writes.Lock()
	defer writes.Unlock()
	info, err := t.root.Lstat(from)
	if err != nil {
		return "", err
	}
	// The folder it is in already, under whatever name.
	parent, err := t.root.Stat(path.Dir(from))
	if err == nil && os.SameFile(parent, dest) {
		return from, nil
	}
	otherDisk := err == nil && apart(parent, dest)
	if strings.HasPrefix(folder+"/", from+"/") || t.within(folder, info) {
		return "", ErrInside
	}
	to := path.Join(folder, path.Base(from))
	was, _ := t.unlinked(from) // before the move, which may take away a link on the way
	_, free := t.root.Lstat(to)
	if err = t.place(from, to, info, replace, otherDisk, *moved); err != nil && !errors.Is(err, ErrLeft) {
		return "", err
	}
	*moved = append(*moved, info)
	if kit != nil {
		t.change = t.change.moved(context.Background(), kit, &step{from: from, to: to, was: was, replaced: free == nil})
	}
	return to, err
}

// place moves from, which info describes, to to, or says what has the name there.
func (t *Tree) place(from, to string, info fs.FileInfo, replace, otherDisk bool, moved []fs.FileInfo) error {
	there, err := t.root.Lstat(to)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return t.carry(from, to, info)
	case err != nil:
		return err
	case slices.ContainsFunc(moved, func(m fs.FileInfo) bool { return os.SameFile(m, there) }):
		return ErrTwice
	case (replace || otherDisk) && t.within(path.Dir(from), there):
		return ErrHolds
	case otherDisk: // whoever copies it asks what to do about the name
		return ErrApart
	case !replace:
		return ErrExists
	}
	return t.replaceEntry(from, to, info, there)
}

// carry is move for an entry that may lie on another file system.
func (t *Tree) carry(from, to string, info fs.FileInfo) error {
	if err := fault("move"); err != nil {
		return changeError(err)
	}
	return t.move(from, to, info)
}

// within reports whether dir or a folder above it is the entry info describes.
func (t *Tree) within(dir string, info fs.FileInfo) bool {
	for ; dir != "."; dir = path.Dir(dir) {
		if at, err := t.root.Stat(dir); err == nil && os.SameFile(at, info) {
			return true
		}
	}
	return false
}

// replaceEntry moves from to to, where old is. The old entry is put aside first and removed only after the move,
// so a failure loses neither of the two.
func (t *Tree) replaceEntry(from, to string, info, old fs.FileInfo) error {
	aside := path.Join(path.Dir(to), ".qcrew-replaced-"+rand.Text())
	if err := t.root.Rename(to, aside); err != nil {
		return changeError(err)
	}
	err := fault("replace")
	if err == nil {
		err = t.carry(from, to, info)
	}
	if err != nil {
		if back := t.move(aside, to, old); back != nil {
			return fmt.Errorf("%w; %w as %s", err, ErrAside, path.Base(aside))
		}
		return err
	}
	if err := t.root.RemoveAll(aside); err != nil {
		return fmt.Errorf("%w and is kept as %s", ErrLeft, path.Base(aside))
	}
	return nil
}
