package git_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

func exists(root, name string) bool {
	_, err := os.Stat(filepath.Join(root, name))
	return err == nil
}

func TestStashRoundTrip(t *testing.T) {
	root := newRepo(t)
	write(t, root, "a.txt", "changed\n")
	write(t, root, "new.txt", "new\n")
	if err := git.StashPush(t.Context(), root, "my work", false); err != nil {
		t.Fatal(err)
	}
	// Tracked changes go, an untracked file stays unless asked for.
	if !exists(root, "new.txt") || gitIn(t, root, "status", "--porcelain", "--untracked-files=no") != "" {
		t.Error("the stash took the wrong things")
	}
	if err := git.StashPush(t.Context(), root, "", true); err != nil {
		t.Fatal(err)
	}
	if exists(root, "new.txt") {
		t.Error("the untracked file stayed")
	}
	stashBack(t, root)
}

func stashBack(t *testing.T, root string) {
	t.Helper()
	list, err := git.Stashes(t.Context(), root)
	if err != nil || len(list) != 2 || list[0].Ref != "stash@{0}" || !strings.HasPrefix(list[1].Message, "On main: my work") || list[1].When.IsZero() {
		t.Fatalf("got %+v, %v", list, err)
	}
	if err := git.StashApply(t.Context(), root, "stash@{0}"); err != nil || !exists(root, "new.txt") {
		t.Fatalf("apply: %v", err)
	}
	if list, _ = git.Stashes(t.Context(), root); len(list) != 2 {
		t.Error("apply dropped the entry")
	}
	gitIn(t, root, "checkout", "--", ".")
	gitIn(t, root, "clean", "-fq")
	if err := git.StashPop(t.Context(), root, "stash@{1}"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(b) != "changed\n" {
		t.Errorf("got %q", b)
	}
	if err := git.StashDrop(t.Context(), root, "stash@{0}"); err != nil {
		t.Fatal(err)
	}
	if list, _ = git.Stashes(t.Context(), root); len(list) != 0 {
		t.Errorf("got %+v", list)
	}
}

// TestStashRefs takes nothing but the name of an entry, so that no option or revision gets through.
func TestStashRefs(t *testing.T) {
	root := newRepo(t)
	for _, ref := range []string{"", "--all", "-q", "HEAD", "main", "stash@{0}x", "stash@{-1}", "stash@{now}", "stash@{0}\n"} {
		for _, use := range []func(c context.Context, root, ref string) error{git.StashApply, git.StashPop, git.StashDrop} {
			if err := use(t.Context(), root, ref); err == nil || !strings.Contains(err.Error(), "not supported") {
				t.Errorf("%q: got %v", ref, err)
			}
		}
	}
}
