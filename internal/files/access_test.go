package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/fsystest"
)

// fenced is a tree beside the file kept, with a link out and one that stays inside.
func fenced(t *testing.T) (tr *Tree, dir, out string) {
	t.Helper()
	base := t.TempDir()
	dir, out = filepath.Join(base, "root"), filepath.Join(base, "out")
	put(t, out, "kept", "kept")
	put(t, dir, "d/a", "a")
	symlink(t, filepath.Join("..", "out"), filepath.Join(dir, "way"))
	symlink(t, "d", filepath.Join(dir, "in"))
	return open(t, dir), dir, out
}

func untouched(t *testing.T, out string) {
	t.Helper()
	if got := names(t, out); len(got) != 1 || get(t, out, "kept") != "kept" {
		t.Errorf("outside are %q", got)
	}
}

func TestChangesStayInside(t *testing.T) {
	tr, _, out := fenced(t)
	for _, name := range []string{"../out/new", "way/new"} {
		for _, folder := range []bool{false, true} {
			if _, err := tr.Create(name, folder); err == nil {
				t.Errorf("made %s", name)
			}
		}
	}
	for _, name := range []string{"../out/kept", "way/kept"} {
		if _, err := tr.Rename(name, "new"); err == nil {
			t.Errorf("renamed %s", name)
		}
		if moved, err := tr.Move([]string{name}, "d", true); err != nil || moved[0].Err == nil {
			t.Errorf("moved %s: %v %v", name, moved, err)
		}
	}
	for _, into := range []string{"../out", "way"} {
		if moved, err := tr.Move([]string{"d/a"}, into, true); err == nil {
			t.Errorf("moved into %s: %v", into, moved)
		}
	}
	untouched(t, out)
	if tr.Change() != nil {
		t.Error("something to undo")
	}
}

func TestChangesOfLinksAndBehindThoseInside(t *testing.T) {
	tr, dir, out := fenced(t)
	if _, err := tr.Rename("way", "away"); err != nil {
		t.Error(err)
	}
	if _, err := tr.Create("in/new", false); err != nil || get(t, dir, "d/new") != "" {
		t.Error(err)
	}
	if moved, err := tr.Move([]string{"away"}, "in", false); err != nil || moved[0].Err != nil {
		t.Error(moved, err)
	}
	if info, err := os.Lstat(filepath.Join(dir, "d", "away")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was followed", err)
	}
	untouched(t, out)
}

func refusesChanges(t *testing.T, a *Access, inside string, paths ...string) {
	t.Helper()
	ctx := context.Background()
	for _, at := range paths {
		for what, err := range map[string]error{
			"rename":      a.Rename(ctx, at, a.root+"/new"),
			"rename to":   a.Rename(ctx, inside, at),
			"rename over": a.RenameOver(ctx, inside, at),
			"remove":      a.Remove(ctx, at),
			"create":      a.Create(ctx, at+"2", 0o600, strings.NewReader("")),
			"link":        a.Symlink(ctx, "x", at+"2"),
			"mode":        a.Chmod(ctx, at, 0o700),
		} {
			if err == nil {
				t.Errorf("%s of %s", what, at)
			}
		}
	}
}

func TestAccessConfinesTheKit(t *testing.T) {
	tr, dir, out := fenced(t)
	t.Setenv("HOME", filepath.Join(filepath.Dir(dir), "home"))
	t.Setenv("USERPROFILE", filepath.Join(filepath.Dir(dir), "home"))
	t.Setenv("XDG_DATA_HOME", "")
	ctx := context.Background()
	for _, trash := range []bool{false, true} {
		a, err := tr.Access(ctx, trash)
		if err != nil {
			t.Fatal(err)
		}
		outside := strings.TrimSuffix(a.root, "/root") + "/out"
		inside, err := a.Path("d/a")
		if err != nil || inside != a.root+"/d/a" {
			t.Fatal(inside, err)
		}
		if at, err := a.Path("in/a"); err != nil || at != inside {
			t.Error(at, err)
		}
		for _, bad := range []string{"", "..", "../out/kept", "way/kept", "in/../../out/kept"} {
			if at, err := a.Path(bad); err == nil {
				t.Errorf("%q is %s", bad, at)
			}
		}
		refusesChanges(t, a, inside, outside+"/kept", a.root+"/way/kept", a.root+"/../out/kept", a.root)
		if _, err := a.Stat(ctx, a.root+"/way/kept"); !errors.Is(err, ErrLink) {
			t.Error("looked through the link:", err)
		}
		if _, err := a.Open(ctx, a.root+"/way/kept"); !errors.Is(err, ErrLink) {
			t.Error("read through the link:", err)
		}
		if _, err := a.Lstat(ctx, outside); (err == nil) != trash {
			t.Errorf("a look outside, trash %v: %v", trash, err)
		}
		if a.Can(fsys.CanRun) && !trash {
			t.Error("runs commands")
		}
		if get(t, dir, "d/a") != "a" {
			t.Error("moved away")
		}
	}
	untouched(t, out)
}

func TestAccessStaysInTheOpenFolder(t *testing.T) {
	bin := ownTrash(t)
	tr, dir, _ := fenced(t)
	ctx := context.Background()
	plain, err := tr.Access(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	withTrash, err := tr.Access(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Rename(dir, dir+"-old"), os.MkdirAll(bin, 0o700)); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "d/a", "another")
	if err := withTrash.Rename(ctx, withTrash.root+"/d/a", withTrash.home+"/a"); !errors.Is(err, ErrLink) {
		t.Error("into the trash:", err)
	}
	if err := plain.Remove(ctx, plain.root+"/d/a"); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dir+"-old", "d", "a")); !errors.Is(err, os.ErrNotExist) {
		t.Error("not removed from the open folder", err)
	}
	if get(t, dir, "d/a") != "another" || len(names(t, bin)) != 0 {
		t.Error("changed what took the place of the folder")
	}
}

// The kit itself says what a way has to do. Left out is what Access refuses: links it does not make, absolute ones it
// does not follow, and new content of a file.
func TestAccessKeepsTheContractOfTheKit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	refused := []string{"symlinks", "permissions", "replace", "replace_keeps_the_file", "replace_after_a_change",
		"replace_interrupted", "full_disk"}
	fsystest.Run(t, func(t *testing.T) fsystest.Target {
		if slices.Contains(refused, path.Base(t.Name())) {
			t.Skip("refused here")
		}
		tr, dir := tree(t)
		put(t, dir, "sub/x", "")
		if err := os.Remove(filepath.Join(dir, "sub", "x")); err != nil {
			t.Fatal(err)
		}
		a, err := tr.Access(context.Background(), true)
		if err != nil {
			t.Fatal(err)
		}
		return fsystest.Target{
			FS: a, Dir: a.root + "/sub", Root: os.Geteuid() == 0, UTF8Only: runtime.GOOS == "darwin",
			Link: func(from, to string) error { return os.Link(fsys.Native("", from), fsys.Native("", to)) },
			Fill: func(dir string, n int) error {
				for i := range n {
					if err := os.WriteFile(filepath.Join(fsys.Native("", dir), strconv.Itoa(i)), nil, 0o600); err != nil {
						return err
					}
				}
				return nil
			},
		}
	})
}

func TestAccessTellsOfLinks(t *testing.T) {
	tr, dir, _ := fenced(t)
	symlink(t, filepath.Join(dir, "d", "a"), filepath.Join(dir, "far"))
	symlink(t, "none", filepath.Join(dir, "broken"))
	a, err := tr.Access(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	found, err := fsys.Entries(context.Background(), a, a.root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"way": "../out", "in": "d", "far": a.root + "/d/a", "broken": "none"} {
		got, err := a.Lstat(context.Background(), a.root+"/"+name)
		if err != nil || got != found[name] || got.Mode.Type() != os.ModeSymlink {
			t.Errorf("%s is %+v and listed as %+v, %v", name, got, found[name], err)
		}
		// The folder of the test may be written in another way than the link holds it.
		if name != "far" && got.Link != want || !strings.HasSuffix(got.Link, "/d/a") && name == "far" {
			t.Errorf("%s leads to %q, want %q", name, got.Link, want)
		}
	}
}

// swapped runs do once for each step of the kit, and each time puts a link that leads out in the place of the folder
// d right before that step.
func swapped(t *testing.T, prepare func(tr *Tree) func()) {
	t.Helper()
	for n, swaps := 1, true; swaps; n++ {
		tr, dir, out := fenced(t)
		put(t, out, "a", "outside")
		put(t, out, "b", "outside")
		before := content(t, out)
		do := prepare(tr)
		step := 0
		swaps = false
		setFault(t, func(name string) error {
			if !strings.HasPrefix(name, "kit ") {
				return nil
			}
			if step++; step == n {
				swaps = true
				err := os.Rename(filepath.Join(dir, "d"), filepath.Join(dir, "away"))
				if runtime.GOOS == "windows" && errors.Is(err, fs.ErrPermission) {
					return nil // a file in d is open, which keeps the folder in its place
				}
				if err != nil {
					t.Error(err)
					return nil
				}
				symlink(t, filepath.Join("..", "out"), filepath.Join(dir, "d"))
			}
			return nil
		})
		do()
		if after := content(t, out); after != before {
			t.Errorf("a link before step %d changed the outside from\n%s\nto\n%s", n, before, after)
		}
		if n == 1 && !swaps {
			t.Fatal("no step was seen")
		}
	}
}

func TestNoLinkComesBetween(t *testing.T) {
	undo := func(tr *Tree) func() {
		c := tr.Change()
		if c == nil {
			t.Fatal("nothing to undo")
		}
		return func() { tr.Undo(context.Background(), c, true) }
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, prepare := range map[string]func(tr *Tree) func(){
		"create a file":   func(tr *Tree) func() { return func() { _, _ = tr.Create("d/new", false) } },
		"create a folder": func(tr *Tree) func() { return func() { _, _ = tr.Create("d/new", true) } },
		"rename":          func(tr *Tree) func() { return func() { _, _ = tr.Rename("d/a", "new") } },
		"move":            func(tr *Tree) func() { return func() { _, _ = tr.Move([]string{"d/a"}, "", false) } },
		"undo rename": func(tr *Tree) func() {
			_, err := tr.Rename("d/a", "b")
			must(err)
			return undo(tr)
		},
		"undo a move out of the folder": func(tr *Tree) func() {
			_, err := tr.Move([]string{"d/a"}, "", false)
			must(err)
			return undo(tr)
		},
		"undo a move into the folder": func(tr *Tree) func() {
			_, err := tr.Rename("d/a", "b")
			must(err)
			_, err = tr.Move([]string{"d/b"}, "", false)
			must(err)
			_, err = tr.Move([]string{"b"}, "d", false)
			must(err)
			return undo(tr)
		},
	} {
		t.Run(name, func(t *testing.T) { swapped(t, prepare) })
	}
}

func TestNoLinkComesBetweenAndTheTrash(t *testing.T) {
	bin := ownTrash(t)
	undo := func(tr *Tree) func() {
		c := tr.Change()
		if c == nil {
			t.Fatal("nothing to undo")
		}
		return func() { tr.Undo(context.Background(), c, true) }
	}
	for name, prepare := range map[string]func(tr *Tree) func(){
		"delete": func(tr *Tree) func() { return func() { tr.Trash(context.Background(), []string{"d/a"}) } },
		"undo a new file": func(tr *Tree) func() {
			if _, err := tr.Create("d/b", false); err != nil {
				t.Fatal(err)
			}
			return undo(tr)
		},
		"undo a new folder": func(tr *Tree) func() {
			if _, err := tr.Create("d/b", true); err != nil {
				t.Fatal(err)
			}
			return undo(tr)
		},
		"take back": func(tr *Tree) func() {
			if _, err := tr.Rename("d/a", "c"); err != nil {
				t.Fatal(err)
			}
			if out := tr.Trash(context.Background(), []string{"d/c"}); out[0].Err != nil {
				t.Fatal(out[0].Err)
			}
			return undo(tr)
		},
	} {
		t.Run(name, func(t *testing.T) { swapped(t, prepare) })
	}
	if got := content(t, bin); strings.Contains(got, "outside") {
		t.Error("the trash took from outside:", got)
	}
}

func TestTheFolderOfTheTrashIsNoLink(t *testing.T) {
	bin := ownTrash(t)
	tr, dir, out := fenced(t)
	put(t, bin, "files/own", "own")
	way, err := tr.Access(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	symlink(t, out, filepath.Join(bin, "way"))
	from, err := way.Path("d/a")
	if err != nil {
		t.Fatal(err)
	}
	ctx, trash := context.Background(), bin
	for _, move := range []func(ctx context.Context, from, to string) error{way.Rename, way.RenameOver} {
		if err := move(ctx, from, trash+"/way/a"); !errors.Is(err, ErrLink) {
			t.Errorf("moved through a link: %v", err)
		}
		if err := move(ctx, trash+"/way/kept", from); !errors.Is(err, ErrLink) {
			t.Errorf("took through a link: %v", err)
		}
	}
	untouched(t, out)
	if get(t, dir, "d/a") != "a" {
		t.Error("the entry is gone")
	}
}

// macOS may keep a program from reading the trash, while it may still move into it and out of it.
func TestTheTrashNeedsNoRightToReadIt(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs the read permission of Unix, which root does not")
	}
	bin := ownTrash(t)
	tr, dir, _ := fenced(t)
	// The first move makes the trash.
	put(t, dir, "d/b", "b")
	if got := tr.Trash(context.Background(), []string{"d/b"}); got[0].Err != nil {
		t.Fatal(got[0].Err)
	}
	var folders []string
	if err := filepath.WalkDir(bin, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			folders = append(folders, p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		if err := os.Chmod(folder, 0o300); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	}
	if got := tr.Trash(context.Background(), []string{"d/a"}); got[0].Err != nil {
		t.Fatal(got[0].Err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "d/a")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("the entry stayed:", err)
	}
	change := tr.Change()
	if change == nil {
		t.Fatal("nothing to undo")
	}
	for _, u := range tr.Undo(context.Background(), change, false) {
		if u.Err != nil {
			t.Fatal(u.Err)
		}
	}
	if get(t, dir, "d/a") != "a" {
		t.Error("the entry did not come back")
	}
}
