package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestGitCompare(t *testing.T) {
	c, at, dir := gitSpace(t)
	repo := filepath.Join(dir, "a")
	gitAt(t, repo, "checkout", "-qb", "feat")
	gitAt(t, repo, "mv", "kept", "moved")
	put(t, filepath.Join(repo, "blob"), "a\x00b")
	commitAll(t, repo, "on feat")
	gitAt(t, repo, "checkout", "-q", "main")
	put(t, filepath.Join(repo, "mine"), "1\n2\n")
	commitAll(t, repo, "on main")
	gitAt(t, repo, "checkout", "-q", "--orphan", "alone")
	commitAll(t, repo, "alone")
	gitAt(t, repo, "checkout", "-q", "main")

	read := func(old, new string, since bool) (out api.GitCompare) {
		c.must(api.MethodGitCompare, api.GitCompareRead{GitAt: at, Old: old, New: new, SinceBase: since}, &out)
		return out
	}
	paths := func(out api.GitCompare) (all string) {
		for _, f := range out.Files {
			all += f.Index + " " + f.From + ">" + f.Path + ";"
		}
		return all
	}
	since := read("refs/heads/main", "refs/heads/feat", true)
	if got := paths(since); got != "A >blob;R kept>moved;" || !since.SinceBase || !since.Files[0].Binary || since.Files[1].Binary {
		t.Errorf("since base: %q %+v", got, since)
	}
	full := read(since.Old, since.New, false)
	if got := paths(full); got != "A >blob;D >mine;R kept>moved;" || full.Removed != 2 {
		t.Errorf("full: %q %+v", got, full)
	}
	if back := read(since.New, since.Old, false); back.Added != 2 {
		t.Errorf("swapped: %+v", back)
	}
	if same := read("HEAD", "refs/heads/main", false); len(same.Files) != 0 {
		t.Errorf("same: %+v", same)
	}
	if none := read("refs/heads/main", "refs/heads/alone", true); none.Missing != api.CompareNoBase || none.SinceBase {
		t.Errorf("no base: %+v", none)
	}

	var diff api.GitDiff
	c.must(api.MethodGitCompareDiff, api.GitCompareDiffRead{GitAt: at, From: full.Old, New: since.New, Path: "mine"}, &diff)
	if diff.Total != 2 {
		t.Errorf("diff: %+v", diff)
	}

	refusesBadStates(t, c, at, repo, since)
}

// refusesBadStates checks what a client may name, and that the commits outlive their branch.
func refusesBadStates(t *testing.T, c *testClient, at api.GitAt, repo string, since api.GitCompare) {
	t.Helper()
	read := func(old, new string, sinceBase bool) (out api.GitCompare) {
		c.must(api.MethodGitCompare, api.GitCompareRead{GitAt: at, Old: old, New: new, SinceBase: sinceBase}, &out)
		return out
	}
	// A branch may look like an option. It is only read as the branch it is.
	gitAt(t, repo, "update-ref", "refs/heads/-x", "feat")
	if got := read("HEAD", "refs/heads/-x", false); got.New != since.New {
		t.Errorf("dash branch: %+v", got)
	}
	for _, bad := range []string{"-x", "--all", "main", "HEAD~1"} {
		c.wantCode(api.CodeInvalid, api.MethodGitCompare, api.GitCompareRead{GitAt: at, Old: "HEAD", New: bad})
		c.wantCode(api.CodeInvalid, api.MethodGitCompareDiff, api.GitCompareDiffRead{GitAt: at, From: bad, New: since.New, Path: "mine"})
	}
	c.wantCode(api.CodeNotFound, api.MethodGitCompare, api.GitCompareRead{GitAt: at, Old: "HEAD", New: "refs/heads/feat~1"})

	// The commits stay when the branch is gone.
	gitAt(t, repo, "update-ref", "-d", "refs/heads/feat")
	gitAt(t, repo, "update-ref", "-d", "refs/heads/-x")
	if got := read(since.Old, since.New, true); len(got.Files) != len(since.Files) {
		t.Errorf("deleted branch: %+v", got)
	}
}

func TestGitCompareInAShallowClone(t *testing.T) {
	c, at, dir := gitSpace(t)
	origin := filepath.Join(dir, "a")
	gitAt(t, origin, "checkout", "-qb", "feat")
	put(t, filepath.Join(origin, "x"), "x\n")
	commitAll(t, origin, "on feat")
	gitAt(t, origin, "checkout", "-q", "main")
	put(t, filepath.Join(origin, "y"), "y\n")
	commitAll(t, origin, "on main")
	gitAt(t, dir, "clone", "-q", "--depth", "1", "--no-single-branch", "file://"+filepath.ToSlash(origin), "b")
	if _, err := os.Stat(filepath.Join(dir, "b", ".git", "shallow")); err != nil {
		t.Fatal(err)
	}
	at.Repo = "b"
	var out api.GitCompare
	c.must(api.MethodGitCompare, api.GitCompareRead{
		GitAt: at, Old: "HEAD", New: "refs/remotes/origin/feat", SinceBase: true,
	}, &out)
	if out.Missing != api.CompareShallow || len(out.Files) != 2 {
		t.Errorf("shallow: %+v", out)
	}
}
