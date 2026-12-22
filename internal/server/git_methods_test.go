package server

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// gitAt runs git in dir for the setup of a test.
func gitAt(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	set := []string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}
	cmd := exec.Command("git", append(set, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commitAll(t *testing.T, dir, message string) {
	t.Helper()
	gitAt(t, dir, "add", "-A")
	gitAt(t, dir, "commit", "-qm", message)
}

// gitSpace makes a space with the repository "a" and returns where it is.
func gitSpace(t *testing.T) (c *testClient, at api.GitAt, dir string) {
	t.Helper()
	dir = t.TempDir()
	repo := filepath.Join(dir, "a")
	gitAt(t, repo, "init", "-q", "-b", "main")
	put(t, filepath.Join(repo, "kept"), "one\n")
	commitAll(t, repo, "first")
	c, _ = startServer(t, newFake()).attach(80, 24)
	return c, api.GitAt{Space: c.space(api.Launch{Dir: dir}).Space, Repo: "a"}, dir
}

func TestGitStaysInTheSpace(t *testing.T) {
	c, at, dir := gitSpace(t)
	outside := t.TempDir()
	gitAt(t, outside, "init", "-q")
	put(t, filepath.Join(outside, "secret"), "hidden-content\n")
	commitAll(t, outside, "secret")
	linked := os.Symlink(outside, filepath.Join(dir, "link")) == nil
	if linked {
		if err := os.MkdirAll(filepath.Join(dir, "b"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(outside, ".git"), filepath.Join(dir, "b", ".git")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "a", "peek")); err != nil {
			t.Fatal(err)
		}
	}

	var repos api.GitRepos
	c.must(api.MethodGitRepos, api.GitReposList{Space: at.Space}, &repos)
	if !slices.Equal(repos.Repos, []string{"a"}) {
		t.Errorf("repos: %q", repos.Repos)
	}
	for _, repo := range []string{"", "..", "a/..", "../" + filepath.Base(outside), outside, "link", "b", "a/.git"} {
		c.wantCode(api.CodeNotFound, api.MethodGitStatus, api.GitStatusRead{GitAt: api.GitAt{Space: at.Space, Repo: repo}})
	}
	for _, path := range []string{"../secret", "--output=x", filepath.Join(outside, "secret")} {
		c.wantCode(api.CodeNotFound, api.MethodGitDiff, api.GitDiffRead{GitAt: at, Path: path})
	}
	c.wantCode(api.CodeInvalid, api.MethodGitLog, api.GitLogRead{GitAt: at, From: "--all"})
	c.wantCode(api.CodeInvalid, api.MethodGitCommit, api.GitCommitRead{GitAt: at, Commit: "--all"})
	if linked {
		var d api.GitDiff
		c.must(api.MethodGitDiff, api.GitDiffRead{GitAt: at, Path: "peek"}, &d)
		if got := fmt.Sprint(d.Hunks); strings.Contains(got, "hidden-content") {
			t.Errorf("the diff of a link shows what it points to: %s", got)
		}
	}
}

func TestGitOfAFolderInARepository(t *testing.T) {
	c, _, dir := gitSpace(t)
	inner := filepath.Join(dir, "a", "x", "y")
	gitAt(t, filepath.Join(inner, "own"), "init", "-q")
	space := c.space(api.Launch{Dir: inner}).Space
	var repos api.GitRepos
	c.must(api.MethodGitRepos, api.GitReposList{Space: space}, &repos)
	if !slices.Equal(repos.Repos, []string{"../..", "own"}) {
		t.Errorf("repos: %q", repos.Repos)
	}
	var page api.GitHistory
	c.must(api.MethodGitLog, api.GitLogRead{GitAt: api.GitAt{Space: space, Repo: "../.."}}, &page)
	if len(page.Commits) != 1 {
		t.Errorf("history: %+v", page)
	}
	c.wantCode(api.CodeNotFound, api.MethodGitStatus, api.GitStatusRead{GitAt: api.GitAt{Space: space, Repo: ".."}})
}

// readDiff puts the parts of a diff together.
func readDiff(t *testing.T, c *testClient, method string, ask func(offset int) any) (lines []string, parts int, shortened int) {
	t.Helper()
	for offset := 0; ; parts++ {
		var d api.GitDiff
		c.must(method, ask(offset), &d)
		for _, h := range d.Hunks {
			lines = append(lines, h.Lines...)
			shortened += len(h.Shortened)
		}
		if offset = d.Next; offset == 0 {
			if d.Total != len(lines) {
				t.Errorf("%d lines of %d", len(lines), d.Total)
			}
			return lines, parts + 1, shortened
		}
	}
}

func TestGitStatusAndLargeDiff(t *testing.T) {
	c, at, dir := gitSpace(t)
	repo := filepath.Join(dir, "a")
	var big strings.Builder
	for i := range 20_000 {
		fmt.Fprintf(&big, "%05d <%s>\n", i, strings.Repeat("x", 90))
	}
	put(t, filepath.Join(repo, "big"), big.String())
	put(t, filepath.Join(repo, "long"), strings.Repeat("\x01", 600<<10)+"\nend")
	put(t, filepath.Join(repo, "kept"), "two\n")

	read := api.GitStatusRead{GitAt: at}
	var first, again, changed api.GitStatus
	c.must(api.MethodGitStatus, read, &first)
	read.Revision = first.Revision
	c.must(api.MethodGitStatus, read, &again)
	// The file is still just "modified": only its content differs.
	put(t, filepath.Join(repo, "kept"), "three\n")
	c.must(api.MethodGitStatus, read, &changed)
	if len(first.Changes) != 3 || !again.Unchanged || again.Changes != nil || changed.Unchanged {
		t.Errorf("status: %+v %+v %+v", first, again, changed)
	}

	lines, parts, _ := readDiff(t, c, api.MethodGitDiff, func(o int) any { return api.GitDiffRead{GitAt: at, Path: "big", Offset: o} })
	if len(lines) != 20_000 || parts < 2 || !strings.HasPrefix(lines[19_999], "+19999 ") {
		t.Errorf("%d lines in %d parts", len(lines), parts)
	}
	lines, _, shortened := readDiff(t, c, api.MethodGitDiff, func(o int) any { return api.GitDiffRead{GitAt: at, Path: "long", Offset: o} })
	if len(lines) != 2 || shortened != 1 || len(lines[0]) != maxDiffLine+1 || lines[1] != "+end" {
		t.Errorf("long line: %d lines, %d shortened", len(lines), shortened)
	}
	c.wantCode(api.CodeNotFound, api.MethodGitDiff, api.GitDiffRead{GitAt: at, Path: "kept", Staged: true})
}

func TestGitHistoryAndBranches(t *testing.T) {
	c, at, dir := gitSpace(t)
	repo := filepath.Join(dir, "a")
	for i := range 4 {
		put(t, filepath.Join(repo, fmt.Sprint("f", i%2)), fmt.Sprintln(i))
		commitAll(t, repo, fmt.Sprint("number ", i))
	}
	gitAt(t, repo, "branch", "other", "HEAD~1")

	var subjects []string
	read := api.GitLogRead{GitAt: at, Limit: 2}
	for {
		var page api.GitHistory
		c.must(api.MethodGitLog, read, &page)
		for _, commit := range page.Commits {
			subjects = append(subjects, commit.Subject)
		}
		if read.Skip = page.Next; page.Next == 0 {
			break
		}
	}
	if !slices.Equal(subjects, []string{"number 3", "number 2", "number 1", "number 0", "first"}) {
		t.Errorf("history: %q", subjects)
	}
	var of api.GitHistory
	c.must(api.MethodGitLog, api.GitLogRead{GitAt: at, From: "other", Path: "f0"}, &of)
	if len(of.Commits) != 2 || of.Commits[0].Subject != "number 2" {
		t.Fatalf("history of a file: %+v", of)
	}

	var commit api.GitCommitFiles
	c.must(api.MethodGitCommit, api.GitCommitRead{GitAt: at, Commit: of.Commits[0].ID}, &commit)
	if len(commit.Files) != 1 || commit.Files[0].Path != "f0" || commit.Files[0].Index != "M" {
		t.Errorf("commit: %+v", commit)
	}
	lines, _, _ := readDiff(t, c, api.MethodGitCommitDiff, func(o int) any {
		return api.GitCommitDiffRead{GitAt: at, Commit: commit.Commit.ID, Path: "f0", Offset: o}
	})
	if !slices.Equal(lines, []string{"-0", "+2"}) {
		t.Errorf("diff of a commit: %q", lines)
	}

	ask := api.GitBranchesRead{GitAt: at}
	var branches, same api.GitBranches
	c.must(api.MethodGitBranches, ask, &branches)
	ask.Revision = branches.Revision
	c.must(api.MethodGitBranches, ask, &same)
	if len(branches.Branches) != 2 || !same.Unchanged {
		t.Errorf("branches: %+v %+v", branches, same)
	}

	gitAt(t, filepath.Join(dir, "new"), "init", "-q")
	var none api.GitHistory
	c.must(api.MethodGitLog, api.GitLogRead{GitAt: api.GitAt{Space: at.Space, Repo: "new"}}, &none)
	if len(none.Commits) != 0 {
		t.Errorf("history before the first commit: %+v", none)
	}
}
