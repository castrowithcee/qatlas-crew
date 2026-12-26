package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceBrokenOffKeepsBoth(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "d/in", "new")
	put(t, dir, "to/d/old", "old")
	broken := errors.New("broken off")
	setFault(t, func(string) error { return broken })
	out, err := tr.Move([]string{"d"}, "to", true)
	if err != nil || !errors.Is(out[0].Err, broken) || out[0].To != "" {
		t.Fatal(out, err)
	}
	if get(t, dir, "d/in") != "new" || get(t, dir, "to/d/old") != "old" || len(names(t, dir+"/to")) != 1 {
		t.Error("lost or left behind")
	}
}

// linked returns a tree with the folder d, which holds x and y, and the links l and sub/deep to it.
func linked(t *testing.T) (*Tree, string) {
	t.Helper()
	tr, dir := tree(t)
	put(t, dir, "d/x", "x")
	put(t, dir, "d/y/in", "y")
	put(t, dir, "d/stays", "stays")
	put(t, dir, "sub/z", "z")
	put(t, dir, "to/other", "")
	link(t, "d", filepath.Join(dir, "l"))
	link(t, filepath.Join("..", "d"), filepath.Join(dir, "sub", "deep"))
	return tr, dir
}

func TestMoveWhatIsBehindALink(t *testing.T) {
	tr, dir := linked(t)
	paths := []string{"l", "l/x", "sub", "sub/deep/y", "sub/deep/y/in", "sub/deep", "sub/z", "sub/z", "l/none"}
	want := []string{"to/l", "to/x", "to/sub", "to/y", "to/y/in", "to/sub/deep", "to/sub/z", "to/sub/z", ""}
	out, err := tr.Move(paths, "to", false)
	if err != nil {
		t.Fatal(err)
	}
	for i, o := range out {
		if o.Path != paths[i] || o.To != want[i] || (o.Err != nil) != (want[i] == "") {
			t.Errorf("%+v, want %q", o, want[i])
		}
	}
	if get(t, dir, "to/x") != "x" || get(t, dir, "to/y/in") != "y" || get(t, dir, "d/stays") != "stays" {
		t.Error("moved something else")
	}
	for _, name := range []string{"to/l", "to/sub/deep"} {
		if info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name))); err != nil || info.IsDir() {
			t.Errorf("%s is no link: %v", name, err)
		}
	}
}

func TestRemoveWhatIsBehindALink(t *testing.T) {
	for _, all := range []bool{true, false} {
		tr, dir := linked(t)
		out := tr.RemoveMany([]string{"l", "l/x", "sub/deep", "sub/deep/y/in", "l/none"}, all)
		for i, o := range out {
			if missing := i == len(out)-1; missing != errors.Is(o.Err, fs.ErrNotExist) || !missing && o.Err != nil {
				t.Errorf("all %v: %+v", all, o)
			}
		}
		if got := names(t, filepath.Join(dir, "d")); len(got) != 2 || get(t, dir, "d/stays") != "stays" {
			t.Errorf("all %v: left %q", all, got)
		}
		if got := names(t, filepath.Join(dir, "d", "y")); len(got) != 0 {
			t.Errorf("all %v: left %q", all, got)
		}
		if _, err := os.Lstat(filepath.Join(dir, "l")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("all %v: the link is there: %v", all, err)
		}
	}
}
