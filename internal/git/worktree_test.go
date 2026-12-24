package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

// linked adds a working tree for the new branch topic and returns its path.
func linked(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "side")
	if err := git.AddWorktree(t.Context(), root, path, "topic", "", true); err != nil {
		t.Fatal(err)
	}
	return path
}

func hasBranch(t *testing.T, root, name string) bool {
	t.Helper()
	return gitIn(t, root, "branch", "--list", name) != ""
}

func TestWorktreesList(t *testing.T) {
	root := newRepo(t)
	path := linked(t, root)
	list, err := git.Worktrees(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].Main || list[0].Branch != "main" || list[1].Main || list[1].Branch != "topic" || !samePlace(list[1].Path, path) {
		t.Fatalf("got %+v", list)
	}
	// An existing branch, taken from the side of the linked tree.
	gitIn(t, root, "branch", "other")
	again := filepath.Join(t.TempDir(), "again")
	if err := git.AddWorktree(t.Context(), root, again, "other", "", false); err != nil {
		t.Fatal(err)
	}
	if list, _ = git.Worktrees(t.Context(), path); len(list) != 3 || list[2].Branch != "other" {
		t.Errorf("got %+v", list)
	}
	// A branch another working tree has is refused, and so is a name that passes for an option.
	if err := git.AddWorktree(t.Context(), root, filepath.Join(t.TempDir(), "x"), "topic", "", false); err == nil {
		t.Error("a branch in use was taken")
	}
	if err := git.AddWorktree(t.Context(), root, filepath.Join(t.TempDir(), "y"), "--detach", "", true); err == nil {
		t.Error("an option passed for a branch")
	}
	if err := git.AddWorktree(t.Context(), root, filepath.Join(t.TempDir(), "z"), "from", "--detach", true); err == nil {
		t.Error("a base that passes for an option was taken")
	}
}

func samePlace(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// TestRemoveWorktreeKeepsChanges is the safety of removing: a change, tracked or not, stops it until it is confirmed,
// and the branch is there in the end.
func TestRemoveWorktreeKeepsChanges(t *testing.T) {
	for name, change := range map[string]func(string){
		"modified":  func(p string) { write(t, p, "a.txt", "changed\n") },
		"untracked": func(p string) { write(t, p, "new.txt", "new\n") },
	} {
		t.Run(name, func(t *testing.T) {
			root := newRepo(t)
			path := linked(t, root)
			change(path)
			if err := git.RemoveWorktree(t.Context(), root, path, false); err == nil {
				t.Fatal("removed a working tree with a change")
			}
			if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
				t.Fatalf("the working tree was touched: %v", err)
			}
			if err := git.RemoveWorktree(t.Context(), root, path, true); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("still there: %v", err)
			}
			if !hasBranch(t, root, "topic") {
				t.Error("the branch is gone")
			}
		})
	}
}

func TestRemoveWorktreeClean(t *testing.T) {
	root := newRepo(t)
	path := linked(t, root)
	if err := git.RemoveWorktree(t.Context(), root, path, false); err != nil {
		t.Fatal(err)
	}
	if !hasBranch(t, root, "topic") {
		t.Error("the branch is gone")
	}
	if list, _ := git.Worktrees(t.Context(), root); len(list) != 1 {
		t.Errorf("got %+v", list)
	}
}

func TestRemoveWorktreeNeverMain(t *testing.T) {
	root := newRepo(t)
	path := linked(t, root)
	for _, force := range []bool{false, true} {
		// Asked from the main tree and from the linked one, as the path of the main tree.
		for _, from := range []string{root, path} {
			if err := git.RemoveWorktree(t.Context(), from, root, force); !errors.Is(err, git.ErrMainWorktree) {
				t.Errorf("from %s, force %v: got %v", from, force, err)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); err != nil {
		t.Error(err)
	}
	if err := git.RemoveWorktree(t.Context(), root, t.TempDir(), true); err == nil {
		t.Error("removed a folder that is no working tree")
	}
}

// TestLinked sorts working trees to their repository, whether the root is the main one or a linked one, and keeps a
// submodule apart.
func TestLinked(t *testing.T) {
	root := newRepo(t)
	path := linked(t, root)
	lib := newRepo(t)
	gitIn(t, root, "-c", "protocol.file.allow=always", "submodule", "add", "-q", lib, "lib")
	commit(t, root, "module")
	module := filepath.Join(root, "lib")
	got, err := git.Linked(t.Context(), []string{root, module, path})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[root]) != 1 || !samePlace(got[root][0].Path, path) || len(got[module]) != 0 {
		t.Fatalf("got %+v", got)
	}
	// Without the main root among the roots, the linked one still belongs to its repository.
	got, err = git.Linked(t.Context(), []string{path})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	for key, linked := range got {
		if !samePlace(key, root) || len(linked) != 1 {
			t.Errorf("got %s: %+v", key, linked)
		}
	}
}
