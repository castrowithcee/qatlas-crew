package files

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCreate(t *testing.T) {
	tr, dir := tree(t)
	rev, err := tr.Create("f", false)
	if err != nil || rev != editOf(t, tr, "f").Revision {
		t.Fatal(rev, err)
	}
	if _, err := tr.Create("d", true); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "d/kept", "kept")
	for _, c := range []struct {
		name string
		dir  bool
		want error
	}{
		{"d/kept", false, ErrExists}, {"d/kept", true, ErrExists}, {"d", false, ErrExists}, {"d", true, ErrExists},
		{"", false, ErrRoot}, {"../f", false, ErrOutside}, {"a\nb", false, ErrName},
		{strings.Repeat("x", 256), false, ErrName},
	} {
		if _, err := tr.Create(c.name, c.dir); !errors.Is(err, c.want) {
			t.Errorf("%q: %v", c.name, err)
		}
	}
	if get(t, dir, "d/kept") != "kept" {
		t.Error("overwritten")
	}
}

func TestNamesOfWindows(t *testing.T) {
	for _, name := range []string{"a<b", "a:b", `a\b`, "a?", "a|", "con", "NUL.txt", "lpt1.tar.gz", "a.", "a ", "aux .c"} {
		if usableName(name, true) {
			t.Errorf("%q was taken", name)
		}
	}
	for _, name := range []string{"a.b", "console", "-rf", ".hidden", "com10"} {
		if !usableName(name, true) {
			t.Errorf("%q was refused", name)
		}
	}
}

func TestRename(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "d/a", "a")
	put(t, dir, "d/b", "b")
	put(t, dir, "e/f", "")
	for from, to := range map[string]string{"d/a": "b", "d": "e"} {
		if _, err := tr.Rename(from, to); !errors.Is(err, ErrExists) {
			t.Errorf("%s to %s: %v", from, to, err)
		}
	}
	for _, c := range []struct {
		from, to string
		want     error
	}{{"", "x", ErrRoot}, {"d/a", "../x", ErrName}, {"d/a", "..", ErrName}, {"d/none", "x", os.ErrNotExist}} {
		if _, err := tr.Rename(c.from, c.to); !errors.Is(err, c.want) {
			t.Errorf("%q to %q: %v", c.from, c.to, err)
		}
	}
	for _, c := range [][3]string{{"d/a", "A", "d/A"}, {"d/A", "c", "d/c"}, {"d", "g", "g"}} {
		if got, err := tr.Rename(c[0], c[1]); err != nil || got != c[2] {
			t.Errorf("%v: %q %v", c, got, err)
		}
	}
	if got := names(t, filepath.Join(dir, "g")); !slices.Equal(got, []string{"b", "c"}) || get(t, dir, "g/c") != "a" {
		t.Error(got)
	}
}

func TestCountAndRemove(t *testing.T) {
	tr, dir := tree(t)
	out := t.TempDir()
	put(t, out, "kept", "kept")
	put(t, dir, "d/sub/a", "")
	put(t, dir, "d/b", "")
	if in, err := tr.Count("d"); err != nil || in != (Inside{Files: 2, Folders: 1}) {
		t.Errorf("%+v %v", in, err)
	}
	if err := tr.Remove("d", false); !errors.Is(err, ErrNotEmpty) || get(t, dir, "d/b") != "" {
		t.Errorf("not empty: %v", err)
	}
	if err := tr.Remove("", true); !errors.Is(err, ErrRoot) {
		t.Errorf("root: %v", err)
	}
	if err := tr.Remove("../x", true); !errors.Is(err, ErrOutside) {
		t.Errorf("outside: %v", err)
	}
	symlink(t, out, filepath.Join(dir, "d", "out"))
	symlink(t, out, filepath.Join(dir, "way"))
	if err := tr.Remove("way/kept", false); err == nil {
		t.Error("removed through a link that leads out")
	}
	if err := tr.Remove("way", true); err != nil {
		t.Error(err)
	}
	if err := tr.Remove("d", true); err != nil {
		t.Error(err)
	}
	if got := names(t, dir); len(got) != 0 || get(t, out, "kept") != "kept" {
		t.Error(got)
	}
}
