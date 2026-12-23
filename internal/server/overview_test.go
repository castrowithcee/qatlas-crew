package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestOverviewOfARepository(t *testing.T) {
	c, at, dir := gitSpace(t)
	repo := filepath.Join(dir, "a")
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitAt(t, repo, "clone", "-q", "--bare", repo, remote)
	gitAt(t, repo, "remote", "add", "origin", remote)
	gitAt(t, repo, "fetch", "-q", "origin")
	gitAt(t, repo, "branch", "-q", "--set-upstream-to=origin/main")
	put(t, filepath.Join(repo, "kept"), "two\n")
	commitAll(t, repo, "second")
	put(t, filepath.Join(repo, "open"), "x\n")
	gitAt(t, repo, "worktree", "add", "-q", "-b", "inside", filepath.Join(dir, "tree"))
	gitAt(t, repo, "worktree", "add", "-q", "-b", "outside", filepath.Join(t.TempDir(), "far"))
	gitAt(t, repo, "push", "-q", "-u", "origin", "outside")
	gitAt(t, repo, "push", "-q", "origin", "--delete", "outside")
	gone := filepath.Join(t.TempDir(), "gone")
	gitAt(t, repo, "worktree", "add", "-q", "-b", "lost", gone)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}

	var got api.OverviewRepo
	c.must(api.MethodOverviewRepo, at, &got)
	want := api.OverviewTree{Branch: "main", Upstream: "origin/main", Ahead: 1, Changes: 1}
	if got.Tree != want || got.Commits != 2 || got.Branches != 4 || got.Linked {
		t.Errorf("repository: %+v", got)
	}
	if len(got.Recent) != 2 || got.Recent[0].Subject != "second" {
		t.Errorf("commits: %+v", got.Recent)
	}
	if len(got.Weeks) != 12 || got.Weeks[11] != 2 || !samePath(got.Path, repo) {
		t.Errorf("weeks %v of %q", got.Weeks, got.Path)
	}
	checkTrees(t, got.Worktrees)

	var linked api.OverviewRepo
	c.must(api.MethodOverviewRepo, api.GitAt{Space: at.Space, Repo: "tree"}, &linked)
	if !linked.Linked || len(linked.Worktrees) != 0 || linked.Tree.Branch != "inside" {
		t.Errorf("linked worktree: %+v", linked)
	}
}

func samePath(a, b string) bool {
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

func checkTrees(t *testing.T, all []api.OverviewWorktree) {
	t.Helper()
	trees := map[string]api.OverviewWorktree{}
	for _, w := range all {
		trees[w.Tree.Branch] = w
	}
	if w := trees["inside"]; !w.Inside || w.Repo != "tree" || w.Tree.Gone || w.Error != "" {
		t.Errorf("worktree inside: %+v", w)
	}
	if w := trees["outside"]; w.Inside || w.Error != "" || !w.Tree.Gone {
		t.Errorf("worktree outside: %+v", w)
	}
	if w := trees["lost"]; w.Error == "" {
		t.Errorf("worktree that is gone: %+v", w)
	}
}

func TestOverviewWithoutCommitOrUpstream(t *testing.T) {
	c, at, dir := gitSpace(t)
	gitAt(t, filepath.Join(dir, "new"), "init", "-q", "-b", "main")
	var got api.OverviewRepo
	c.must(api.MethodOverviewRepo, api.GitAt{Space: at.Space, Repo: "new"}, &got)
	if !got.Tree.Unborn || got.Commits != 0 || got.Branches != 0 || len(got.Recent) != 0 {
		t.Errorf("no commit: %+v", got)
	}
	var old api.OverviewRepo
	c.must(api.MethodOverviewRepo, at, &old)
	if old.Tree.Unborn || old.Tree.Upstream != "" || old.Commits != 1 {
		t.Errorf("no upstream: %+v", old)
	}
	c.wantCode(api.CodeNotFound, api.MethodOverviewRepo, api.GitAt{Space: at.Space, Repo: ".."})
}
