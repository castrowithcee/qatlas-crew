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

// bin puts paths into the trash and returns why each stays.
func bin(tr *Tree, paths ...string) (out []error) {
	for _, o := range tr.Trash(context.Background(), paths) {
		out = append(out, o.Err)
	}
	return out
}

func trashAll(t *testing.T, tr *Tree, paths ...string) *Change {
	t.Helper()
	for i, err := range bin(tr, paths...) {
		if err != nil {
			t.Fatal(paths[i], err)
		}
	}
	return tr.Change()
}

// binnedFrom lists what the trash has from below dir. The machine may have more on other disks.
func binnedFrom(t *testing.T, dir string) (out []Trashed) {
	t.Helper()
	all, err := ListTrash(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		if strings.HasPrefix(e.From, real+string(filepath.Separator)) {
			out = append(out, e)
		}
	}
	return out
}

func onlyBinned(t *testing.T, dir string) Trashed {
	t.Helper()
	all := binnedFrom(t, dir)
	if len(all) != 1 {
		t.Fatalf("the trash has %+v", all)
	}
	return all[0]
}

func TestTrashAndUndo(t *testing.T) {
	bin := ownTrash(t)
	tr, dir := linked(t)
	put(t, dir, "a", "a")
	before := content(t, dir)
	// An entry below another one goes with it, and one behind a link by itself.
	paths := []string{"sub/deep/y", "sub/z", "a", "sub", "l/x", "l", "a"}
	c := trashAll(t, tr, paths...)
	if got := content(t, dir); strings.Contains(got, "sub") || strings.Contains(got, "a=") {
		t.Fatalf("left\n%s", got)
	}
	if got := content(t, bin); !strings.Contains(got, "a=a") {
		t.Errorf("the trash has\n%s", got)
	}
	var went []string
	for _, u := range tr.Undo(context.Background(), c, false) {
		if u.Err != nil || u.To != u.Path {
			t.Errorf("%+v", u)
		}
		went = append(went, u.Path)
	}
	if slices.Sort(went); !slices.Equal(went, []string{"a", "l", "l/x", "sub", "sub/deep/y"}) || !c.Done() {
		t.Error(went)
	}
	if got := content(t, dir); got != before {
		t.Errorf("left\n%s\nwant\n%s", got, before)
	}
	if got := binnedFrom(t, dir); len(got) != 0 {
		t.Errorf("the trash still has %+v", got)
	}
}

func TestTrashNamesWhatStays(t *testing.T) {
	ownTrash(t)
	tr, dir, out := fenced(t)
	put(t, dir, "b", "b")
	got := bin(tr, "", "../out/kept", "way/kept", "gone", "b")
	for i, want := range []error{ErrRoot, ErrOutside, ErrLink, ErrGone, nil} {
		if !errors.Is(got[i], want) {
			t.Errorf("%d: %v, want %v", i, got[i], want)
		}
	}
	if got := back(tr, tr.Change(), false); len(got) != 1 || got["b"] != nil {
		t.Error(got)
	}
	trashAll(t, tr, "way") // the link, not what it leads to
	untouched(t, out)
	if bin(tr, "gone"); tr.Change() != nil {
		t.Error("something to undo")
	}
}

func TestNoTrashKeepsTheEntry(t *testing.T) {
	bin, elsewhere := ownTrash(t), t.TempDir()
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	symlink(t, elsewhere, bin) // the kit uses none that is a link
	tr, dir := tree(t)
	put(t, dir, "a", "a")
	put(t, dir, "d/in", "in")
	before := content(t, dir)
	for _, o := range tr.Trash(context.Background(), []string{"a", "d", "d/in"}) {
		if !errors.Is(o.Err, ErrNoTrash) || WhyKept(o.Err) != "the trash is a link or belongs to somebody else" {
			t.Errorf("%+v", o)
		}
	}
	if got := content(t, dir); got != before || tr.Change() != nil {
		t.Errorf("left\n%s", got)
	}
	if got := names(t, elsewhere); len(got) != 0 {
		t.Error(got)
	}
}

func TestUndoOfTrashReplacesNothing(t *testing.T) {
	out := t.TempDir()
	put(t, out, "kept", "kept")
	for name, c := range map[string]struct {
		meanwhile func(t *testing.T, dir, bin string)
		want      error
	}{
		"taken":  {func(t *testing.T, dir, _ string) { put(t, dir, "from/a/new", "other") }, ErrTaken},
		"no way": {func(t *testing.T, dir, _ string) { remove(t, dir, "from") }, ErrNoFolder},
		"a link out for the folder": {func(t *testing.T, dir, _ string) {
			remove(t, dir, "from")
			symlink(t, out, filepath.Join(dir, "from"))
		}, ErrLink},
		"emptied": {func(t *testing.T, _, bin string) { remove(t, bin, "") }, ErrBinned},
		"another one of that name": {func(t *testing.T, dir, bin string) {
			remove(t, bin, "")
			put(t, dir, "from/a/other", "other")
			other := open(t, dir)
			trashAll(t, other, "from/a")
		}, ErrSince},
	} {
		t.Run(name, func(t *testing.T) {
			bin := ownTrash(t)
			tr, dir := tree(t)
			put(t, dir, "from/a/in", "a")
			put(t, dir, "from/x", "x")
			change := trashAll(t, tr, "from/a")
			keep := filepath.Join(t.TempDir(), "keep") // so that no other folder gets its number
			if name == "another one of that name" {
				if err := os.Rename(bin, keep); err != nil {
					t.Fatal(err)
				}
			}
			c.meanwhile(t, dir, bin)
			before := content(t, dir)
			got := back(tr, change, true)
			if !errors.Is(got["from/a"], c.want) || change.Done() || WhyKept(got["from/a"]) != c.want.Error() {
				t.Errorf("%v, want %v", got, c.want)
			}
			if after := content(t, dir); after != before {
				t.Errorf("changed\n%s\nto\n%s", before, after)
			}
			untouched(t, out)
		})
	}
}

func TestListTrash(t *testing.T) {
	ownTrash(t)
	tr, dir := tree(t)
	put(t, dir, "d/a.txt", "a")
	put(t, dir, "d/keep", "")
	trashAll(t, tr, "d/a.txt")
	first := onlyBinned(t, dir)
	if first.Name != "a.txt" || first.Kind != KindFile || time.Since(first.Deleted) > time.Hour {
		t.Errorf("%+v", first)
	}
	put(t, dir, "d/a.txt", "again")
	trashAll(t, tr, "d/a.txt")
	if got := binnedFrom(t, dir); len(got) != 2 || got[0].Name != "a.txt" || got[1].Name != "a.txt" || got[0].ID == got[1].ID {
		t.Fatalf("%+v", got) // though the trash has given one of them another name
	}

	for _, wrong := range []Shown{{ID: first.ID, From: first.From + "x"}, {ID: "other", From: first.From}, {}} {
		if _, err := Restore(context.Background(), wrong); !errors.Is(err, ErrBinned) {
			t.Errorf("%v: %v", wrong, err)
		}
	}
}

func TestRestoreReplacesNothing(t *testing.T) {
	ownTrash(t)
	tr, dir := tree(t)
	put(t, dir, "d/a.txt", "a")
	trashAll(t, tr, "d/a.txt")
	first, ctx := onlyBinned(t, dir), context.Background()
	put(t, dir, "d/a.txt", "in the way")
	put(t, dir, "d/a 2.txt", "too")
	want := filepath.Join(filepath.Dir(first.From), "a 3.txt")
	if at, err := Restore(ctx, first.Shown); err != nil || at != want ||
		content(t, dir) != "d\nd/a 2.txt=too\nd/a 3.txt=a\nd/a.txt=in the way" {
		t.Error(at, err, content(t, dir))
	}
	remove(t, dir, "d")
	put(t, dir, "d/a.txt", "a")
	trashAll(t, tr, "d/a.txt")
	first = onlyBinned(t, dir)
	put(t, dir, "d/a.txt/in", "a folder")
	if _, err := Restore(ctx, first.Shown); !errors.Is(err, ErrTaken) || get(t, dir, "d/a.txt/in") != "a folder" {
		t.Error(err)
	}
	remove(t, dir, "d")
	if _, err := Restore(ctx, first.Shown); !errors.Is(err, ErrNoFolder) || len(names(t, dir)) != 0 {
		t.Error(err, names(t, dir))
	}
	put(t, dir, "d/keep", "")
	if _, err := Restore(ctx, first.Shown); err != nil || get(t, dir, "d/a.txt") != "a" {
		t.Error(err)
	}
	if _, err := Restore(ctx, first.Shown); !errors.Is(err, ErrBinned) {
		t.Error(err)
	}
}

func TestRestoreFollowsNoLink(t *testing.T) {
	ownTrash(t)
	tr, dir, out := fenced(t)
	put(t, dir, "x/y/a", "a")
	put(t, out, "kept", "kept")
	trashAll(t, tr, "x/y/a")
	e := onlyBinned(t, dir)
	for _, at := range []string{"x/y", "x"} {
		if err := os.Rename(filepath.Join(dir, at), filepath.Join(dir, "away")); err != nil {
			t.Fatal(err)
		}
		target := out
		if at == "x" {
			target = filepath.Join(dir, "away")
		}
		symlink(t, target, filepath.Join(dir, at))
		if _, err := Restore(context.Background(), e.Shown); !errors.Is(err, ErrLink) {
			t.Errorf("%s: %v", at, err)
		}
		untouched(t, out)
		if err := errors.Join(os.Remove(filepath.Join(dir, at)), os.Rename(filepath.Join(dir, "away"), filepath.Join(dir, at))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Restore(context.Background(), e.Shown); err != nil || get(t, dir, "x/y/a") != "a" {
		t.Error(err)
	}
}

// Another program may write the place anew after the list was shown.
func TestRestoreOnlyToTheShownPlace(t *testing.T) {
	bin := ownTrash(t)
	if runtime.GOOS == "darwin" {
		bin = filepath.Join(bin, ".trash-origins")
	} else {
		bin = filepath.Join(bin, "info")
	}
	tr, dir := tree(t)
	put(t, dir, "a", "a")
	put(t, dir, "other/x", "x")
	trashAll(t, tr, "a")
	e := onlyBinned(t, dir)
	info := filepath.Join(bin, "a.trashinfo")
	text, err := os.ReadFile(info)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(info, []byte(strings.Replace(string(text), "/a\n", "/other/a\n", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if now := onlyBinned(t, dir); now.From == e.From {
		t.Fatalf("%+v", now)
	}
	if _, err := Restore(context.Background(), e.Shown); !errors.Is(err, ErrBinned) {
		t.Error(err)
	}
	if got := Erase(context.Background(), []Shown{e.Shown}); !errors.Is(got[0], ErrBinned) {
		t.Error(got)
	}
	if got := content(t, dir); got != "other\nother/x=x" {
		t.Error(got)
	}
}

func TestEraseOnlyWhatWasShown(t *testing.T) {
	ownTrash(t)
	tr, dir, out := fenced(t)
	symlink(t, out, filepath.Join(dir, "d", "out"))
	put(t, dir, "b", "b")
	trashAll(t, tr, "d", "way", "b")
	var shown []Shown
	for _, e := range binnedFrom(t, dir) {
		shown = append(shown, e.Shown)
	}
	put(t, dir, "since", "since")
	trashAll(t, tr, "since")
	if len(shown) != 3 {
		t.Fatal(shown)
	}
	for _, err := range Erase(context.Background(), append(shown, Shown{ID: "other"}))[:3] {
		if err != nil {
			t.Error(err)
		}
	}
	untouched(t, out)
	if e := onlyBinned(t, dir); e.Name != "since" {
		t.Errorf("%+v", e)
	}
	if got := Erase(context.Background(), shown[:1]); !errors.Is(got[0], ErrBinned) {
		t.Error(got)
	}
}

// A home folder may be a link, and then the trash is below one.
func TestEraseBelowALinkedHome(t *testing.T) {
	ownTrash(t)
	home := filepath.Join(t.TempDir(), "home")
	symlink(t, os.Getenv("HOME"), home)
	t.Setenv("HOME", home)
	tr, dir := tree(t)
	put(t, dir, "d/a", "a")
	trashAll(t, tr, "d")
	if got := Erase(context.Background(), []Shown{onlyBinned(t, dir).Shown}); got[0] != nil {
		t.Error(got)
	}
	if got := binnedFrom(t, dir); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestUndoTakesAwayWhatWasPutInThePlace(t *testing.T) {
	ownTrash(t)
	for name, c := range map[string]struct {
		made      bool
		meanwhile func(t *testing.T, dir string)
		want      error
		left      string
	}{
		"as it was":     {true, func(*testing.T, string) {}, nil, "a=mine"},
		"gone":          {true, func(t *testing.T, dir string) { remove(t, dir, "a") }, nil, "a=mine"},
		"written since": {true, func(t *testing.T, dir string) { put(t, dir, "a", "newer") }, ErrSince, "a=newer"},
		"a folder": {true, func(t *testing.T, dir string) {
			remove(t, dir, "a")
			put(t, dir, "a/in", "")
		}, ErrSince, "a\na/in="},
		"written before the look": {false, func(*testing.T, string) {}, ErrTaken, "a=put"},
	} {
		t.Run(name, func(t *testing.T) {
			tr, dir := tree(t)
			put(t, dir, "a", "mine")
			change := trashAll(t, tr, "a")
			put(t, dir, "a", "put")
			tr.Covered(context.Background(), change, func(context.Context) bool { return c.made })
			c.meanwhile(t, dir)
			if got := back(tr, change, false); !errors.Is(got["a"], c.want) || change.Done() != (c.want == nil) {
				t.Errorf("%v, want %v", got, c.want)
			}
			if got := content(t, dir); got != c.left {
				t.Errorf("left %q, want %q", got, c.left)
			}
			if c.want != nil && len(binnedFrom(t, dir)) != 1 {
				t.Error("it is no longer in the trash")
			}
		})
	}
}

func TestUndoPutsBackWhatItMovedAside(t *testing.T) {
	bin := ownTrash(t)
	tr, dir := tree(t)
	put(t, dir, "a", "mine")
	change := trashAll(t, tr, "a")
	put(t, dir, "a", "put")
	tr.Covered(context.Background(), change, func(context.Context) bool { return true })
	if err := os.WriteFile(change.steps[0].bin, []byte("another"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := back(tr, change, false); got["a"] == nil {
		t.Errorf("came back from %s", bin)
	}
	if got := content(t, dir); got != "a=put" {
		t.Errorf("left %q", got)
	}
}
