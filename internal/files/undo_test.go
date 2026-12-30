package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// ownTrash gives the test a home of its own and returns the folder of its trash.
func ownTrash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the Recycle Bin is that of the user")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, ".Trash")
	}
	return filepath.Join(home, ".local", "share", "Trash")
}

// content is every entry of dir by its path, a file with its text and a link with its target.
func content(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		line := filepath.ToSlash(rel)
		switch {
		case d.Type()&os.ModeSymlink != 0:
			target, _ := os.Readlink(p)
			line += " -> " + filepath.ToSlash(target)
		case !d.IsDir():
			b, _ := os.ReadFile(p)
			line += "=" + string(b)
		}
		out = append(out, line)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "\n")
}

func moveAll(t *testing.T, tr *Tree, into string, replace bool, paths ...string) *Change {
	t.Helper()
	out, err := tr.Move(paths, into, replace)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range out {
		if o.Err != nil {
			t.Fatal(o)
		}
	}
	if tr.Change() == nil {
		t.Fatal("nothing to undo")
	}
	return tr.Change()
}

// back undoes c and returns the errors by the path of the entry.
func back(tr *Tree, c *Change, remove bool) (out map[string]error) {
	out = map[string]error{}
	for _, u := range tr.Undo(context.Background(), c, remove) {
		out[u.Path] = u.Err
	}
	return out
}

func TestUndoRename(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "d/a", "a")
	put(t, dir, "e/b", "b")
	symlink(t, "d", filepath.Join(dir, "in"))
	before := content(t, dir)
	for _, c := range [][2]string{{"d/a", "x"}, {"d/a", "A"}, {"d", "x"}, {"in", "x"}, {"in/a", "x"}} {
		to, err := tr.Rename(c[0], c[1])
		if err != nil {
			t.Fatal(c, err)
		}
		change := tr.Change()
		got := tr.Undo(context.Background(), change, false)
		if len(got) != 1 || got[0] != (Undone{Path: to, To: c[0]}) || !change.Done() {
			t.Errorf("%v: %+v", c, got)
		}
		if after := content(t, dir); after != before {
			t.Errorf("%v left\n%s", c, after)
		}
	}
	if _, err := tr.Rename("d/a", "a"); err != nil {
		t.Error(err)
	}
}

func TestUndoMoveOfSeveral(t *testing.T) {
	tr, dir := linked(t)
	before := content(t, dir)
	c := moveAll(t, tr, "to", false, "l", "l/x", "sub", "sub/deep/y", "sub/z", "to/other")
	for _, u := range tr.Undo(context.Background(), c, false) {
		if u.Err != nil || u.To == "" || u.To == u.Path || u.Replaced {
			t.Errorf("%+v", u)
		}
	}
	if after := content(t, dir); after != before || !c.Done() {
		t.Errorf("left\n%s\nwant\n%s", after, before)
	}
}

func TestUndoMoveAfterReplacing(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "a", "new")
	put(t, dir, "d/in", "new")
	put(t, dir, "b", "b")
	put(t, dir, "to/a", "old")
	put(t, dir, "to/d/old", "old")
	c := moveAll(t, tr, "to", true, "a", "d", "b")
	for _, u := range tr.Undo(context.Background(), c, false) {
		if u.Err != nil || u.Replaced != (u.To != "b") {
			t.Errorf("%+v", u)
		}
	}
	if got := content(t, dir); got != "a=new\nb=b\nd\nd/in=new\nto" {
		t.Error(got)
	}
}

// sameLook puts another file of the size and time of to/a in its place.
func sameLook(t *testing.T, dir string) {
	t.Helper()
	at, other := filepath.Join(dir, "to", "a"), filepath.Join(dir, "to", "new")
	info, err := os.Stat(at)
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "to/new", "A")
	if err := errors.Join(os.Chtimes(other, time.Time{}, info.ModTime()), os.Rename(other, at)); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func TestUndoLeavesWhatIsNotAsBefore(t *testing.T) {
	out := t.TempDir()
	put(t, out, "kept", "kept")
	for name, c := range map[string]struct {
		meanwhile func(t *testing.T, dir string)
		want      error
	}{
		"changed":            {func(t *testing.T, dir string) { put(t, dir, "to/a", "changed") }, ErrSince},
		"same size and time": {sameLook, ErrSince},
		"gone":               {func(t *testing.T, dir string) { remove(t, dir, "to/a") }, ErrGone},
		"taken":              {func(t *testing.T, dir string) { put(t, dir, "from/a", "other") }, ErrTaken},
		"folder":             {func(t *testing.T, dir string) { put(t, dir, "from/a/x", "other") }, ErrTaken},
		"no way":             {func(t *testing.T, dir string) { remove(t, dir, "from") }, ErrNoFolder},
		"a link out for the old folder": {func(t *testing.T, dir string) {
			remove(t, dir, "from")
			symlink(t, out, filepath.Join(dir, "from"))
		}, ErrLink},
		"a link for the old folder": {func(t *testing.T, dir string) {
			remove(t, dir, "from")
			symlink(t, "other", filepath.Join(dir, "from"))
		}, ErrLink},
		"a link for the new folder": {func(t *testing.T, dir string) {
			if err := os.Rename(filepath.Join(dir, "to"), filepath.Join(dir, "moved")); err != nil {
				t.Fatal(err)
			}
			symlink(t, "moved", filepath.Join(dir, "to"))
		}, ErrLink},
	} {
		t.Run(name, func(t *testing.T) {
			tr, dir := tree(t)
			put(t, dir, "from/a", "a")
			put(t, dir, "other/b", "b")
			put(t, dir, "to/x", "")
			change := moveAll(t, tr, "to", false, "from/a")
			c.meanwhile(t, dir)
			before := content(t, dir)
			got := back(tr, change, true)
			if !errors.Is(got["to/a"], c.want) || change.Done() {
				t.Errorf("%v, want %v", got, c.want)
			}
			if WhyKept(got["to/a"]) != c.want.Error() {
				t.Error(WhyKept(got["to/a"]))
			}
			if after := content(t, dir); after != before {
				t.Errorf("changed\n%s\nto\n%s", before, after)
			}
			if got := names(t, out); len(got) != 1 {
				t.Error("outside:", got)
			}
		})
	}
}

func TestUndoGoesOnWithTheRest(t *testing.T) {
	tr, dir := tree(t)
	for _, name := range []string{"a", "b", "c"} {
		put(t, dir, name, name)
	}
	put(t, dir, "to/x", "")
	c := moveAll(t, tr, "to", false, "a", "b", "c")
	put(t, dir, "b", "in the way")
	if got := back(tr, c, false); got["to/a"] != nil || !errors.Is(got["to/b"], ErrTaken) || got["to/c"] != nil {
		t.Error(got)
	}
	if err := os.Remove(filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}
	if got := back(tr, c, false); len(got) != 1 || got["to/b"] != nil || !c.Done() || get(t, dir, "b") != "b" {
		t.Error(got)
	}
}

func TestUndoOfAnotherFolderOfThatName(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "d/in", "in")
	put(t, dir, "to/x", "")
	put(t, dir, "other/in", "other")
	c := moveAll(t, tr, "to", false, "d")
	if err := errors.Join(os.Rename(filepath.Join(dir, "to", "d"), filepath.Join(dir, "away")),
		os.Rename(filepath.Join(dir, "other"), filepath.Join(dir, "to", "d"))); err != nil {
		t.Fatal(err)
	}
	if got := back(tr, c, false); !errors.Is(got["to/d"], ErrSince) || get(t, dir, "to/d/in") != "other" {
		t.Error(got)
	}
}

func TestUndoCreate(t *testing.T) {
	bin := ownTrash(t)
	tr, dir := tree(t)
	made := func(name string, folder bool) *Change {
		t.Helper()
		if _, err := tr.Create(name, folder); err != nil {
			t.Fatal(err)
		}
		return tr.Change()
	}
	for _, folder := range []bool{false, true} {
		c := made("new", folder)
		if got := tr.Undo(context.Background(), c, false); len(got) != 1 || got[0] != (Undone{Path: "new"}) || !c.Done() {
			t.Errorf("%+v", got)
		}
	}
	if got := names(t, dir); len(got) != 0 {
		t.Error(got)
	}
	if got := content(t, bin); strings.Count(got, "new") < 2 {
		t.Errorf("the trash has %q", got)
	}

	file, folder := made("f", false), made("d", true)
	put(t, dir, "f", "text")
	put(t, dir, "d/in", "in")
	for _, remove := range []bool{false, true} {
		if got := back(tr, file, remove); !errors.Is(got["f"], ErrSince) {
			t.Error(got)
		}
		if got := back(tr, folder, remove); !errors.Is(got["d"], ErrSince) {
			t.Error(got)
		}
	}
	if get(t, dir, "f") != "text" || get(t, dir, "d/in") != "in" {
		t.Error("lost")
	}
}

func TestUndoCreateWithoutTrash(t *testing.T) {
	bin, elsewhere := ownTrash(t), t.TempDir()
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	symlink(t, elsewhere, bin) // the kit uses none that is a link
	tr, dir := tree(t)
	if _, err := tr.Create("new", false); err != nil {
		t.Fatal(err)
	}
	c := tr.Change()
	got := back(tr, c, false)
	if !errors.Is(got["new"], ErrNoTrash) || WhyKept(got["new"]) == "" || c.Done() || get(t, dir, "new") != "" {
		t.Error(got)
	}
	if got := back(tr, c, true); got["new"] != nil || !c.Done() || len(names(t, dir)) != 0 {
		t.Error(got)
	}
	if got := names(t, elsewhere); len(got) != 0 {
		t.Error(got)
	}
}

// Whoever lists the home folder has the trash below it, and its data folder may be a link that leads out.
func TestTrashBelowTheFolder(t *testing.T) {
	bin := ownTrash(t)
	home := os.Getenv("HOME")
	if runtime.GOOS != "darwin" {
		symlink(t, t.TempDir(), filepath.Join(home, ".local"))
	}
	tr := open(t, home)
	if _, err := tr.Create("new", false); err != nil {
		t.Fatal(err)
	}
	if got := back(tr, tr.Change(), false); got["new"] != nil {
		t.Error(got)
	}
	if slices.Contains(names(t, home), "new") || !strings.Contains(content(t, bin), "new") {
		t.Error("not in the trash")
	}
}
