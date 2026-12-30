package files

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func renameAll(t *testing.T, tr *Tree, pairs ...string) []Named {
	t.Helper()
	var asked []NewName
	for i := 0; i < len(pairs); i += 2 {
		asked = append(asked, NewName{Path: pairs[i], Name: pairs[i+1]})
	}
	got, err := tr.RenameMany(context.Background(), asked)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func renameTree(t *testing.T) (*Tree, string) {
	t.Helper()
	tr, dir := tree(t)
	for _, name := range []string{"a", "b", "c", "d/x", "e/x"} {
		put(t, dir, name, name)
	}
	return tr, dir
}

func TestRenameMany(t *testing.T) {
	for name, pairs := range map[string][]string{
		"swap":           {"a", "b", "b", "a"},
		"chain":          {"a", "b", "b", "c", "c", "z"},
		"case":           {"a", "A", "b", "B"},
		"folders":        {"d/x", "y", "e/x", "y", "a", "a"},
		"folder and in":  {"d", "f", "d/x", "y", "e/x", "d"},
		"swap folders":   {"d", "e", "e", "d", "d/x", "y"},
		"into its names": {"d", "a", "a", "d"},
	} {
		t.Run(name, func(t *testing.T) {
			tr, dir := renameTree(t)
			before := content(t, dir)
			got := renameAll(t, tr, pairs...)
			for i, n := range got {
				if n.Err != nil || filepath.Base(n.To) != pairs[2*i+1] {
					t.Errorf("%+v", n)
				}
				if _, err := tr.root.Lstat(n.To); err != nil {
					t.Error(err)
				}
			}
			change := tr.Change()
			for _, u := range tr.Undo(context.Background(), change, false) {
				if u.Err != nil {
					t.Error(u)
				}
			}
			if !change.Done() || content(t, dir) != before {
				t.Errorf("left\n%s", content(t, dir))
			}
		})
	}
}

func TestRenameManyChecksAllNamesFirst(t *testing.T) {
	tr, dir := renameTree(t)
	before := content(t, dir)
	for want, asked := range map[string][]NewName{
		`"z" is used twice`:           {{"a", "z"}, {"b", "z"}},
		`"c" is taken`:                {{"a", "z"}, {"b", "c"}},
		`"b" is used twice`:           {{"a", "b"}, {"b", "b"}},
		`"p/q" is not a usable name`:  {{"a", "z"}, {"b", "p/q"}},
		`"" is not a usable name`:     {{"a", ""}},
		`"a\nb" is not a usable name`: {{"a", "a\nb"}},
		`"gone" is no longer there`:   {{"a", "z"}, {"gone", "y"}},
		`"a" is selected twice`:       {{"a", "z"}, {"a", "y"}},
	} {
		_, err := tr.RenameMany(context.Background(), asked)
		var refused RefusedNames
		if !errors.As(err, &refused) || string(refused) != want {
			t.Errorf("%v: %v, want %s", asked, err, want)
		}
		if tr.Change() != nil || content(t, dir) != before {
			t.Fatalf("%v changed\n%s", asked, content(t, dir))
		}
	}
	if runtime.GOOS != "linux" {
		return // whether two such names fit depends on the file system
	}
	renameAll(t, tr, "a", "n", "b", "N")
}

func TestUndoRenameManyIsAllOrNothing(t *testing.T) {
	tr, dir := renameTree(t)
	renameAll(t, tr, "a", "b", "b", "a", "c", "z")
	change := tr.Change()
	put(t, dir, "c", "new")
	before := content(t, dir)
	got := back(tr, change, false)
	if !errors.Is(got["z"], ErrTaken) || !errors.Is(got["a"], ErrTogether) || !errors.Is(got["b"], ErrTogether) {
		t.Error(got)
	}
	if change.Done() || content(t, dir) != before {
		t.Errorf("left\n%s", content(t, dir))
	}
	remove(t, dir, "c")
	for path, err := range back(tr, change, false) {
		if err != nil {
			t.Error(path, err)
		}
	}
}

func TestRenameManyNamesWhatKeepsAnInterimName(t *testing.T) {
	tr, dir := renameTree(t)
	calls := 0
	setFault(t, func(step string) error {
		if step != "kit rename" {
			return nil
		}
		if calls++; calls > 1 {
			return errors.New("broken")
		}
		return nil
	})
	got := renameAll(t, tr, "a", "b", "b", "a", "c", "z")
	var interim ErrInterim
	if !errors.As(got[0].Err, &interim) || !strings.HasPrefix(string(interim), ".qcrew-") || got[0].To != string(interim) {
		t.Errorf("%+v", got[0])
	}
	if got[1].Err == nil || got[1].To != "b" || got[2].Err == nil || got[2].To != "c" {
		t.Errorf("%+v %+v", got[1], got[2])
	}
	if WhyKept(got[0].Err) != "it has the interim name "+string(interim) {
		t.Error(WhyKept(got[0].Err))
	}
	setFault(t, func(string) error { return nil })
	for path, err := range back(tr, tr.Change(), false) {
		if err != nil {
			t.Error(path, err)
		}
	}
	if !strings.Contains(content(t, dir), "a=a\nb=b\nc=c") {
		t.Errorf("left\n%s", content(t, dir))
	}
}
