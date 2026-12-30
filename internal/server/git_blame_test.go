package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// blameOf asks who changed the lines of a file below dir.
func blameOf(c *testClient, req api.GitBlameRead) (out api.GitBlame) {
	c.t.Helper()
	c.must(api.MethodGitBlame, req, &out)
	return out
}

func subjects(b api.GitBlame) (out []string) {
	for _, n := range b.Lines {
		out = append(out, b.Commits[n].Subject)
	}
	return out
}

func TestGitBlameFollowsTheVersionsOfAFile(t *testing.T) {
	c, _, dir := gitSpace(t)
	repo := filepath.Join(dir, "a")
	put(t, filepath.Join(repo, "old"), "one\ntwo\nthree\n")
	commitAll(t, repo, "start")
	gitAt(t, repo, "mv", "old", "new")
	put(t, filepath.Join(repo, "new"), "one\nTWO\nthree\n")
	commitAll(t, repo, "rename")
	put(t, filepath.Join(repo, "new"), "one\nTWO\nthree\nfour\n")

	at := api.FilesAt{Root: dir, Path: "a/new"}
	got := blameOf(c, api.GitBlameRead{FilesAt: at})
	if s := strings.Join(subjects(got), ","); s != "start,rename,start," || got.Repo != "a" || got.Name != "new" || got.Shallow {
		t.Fatalf("blame %+v: %q", got, s)
	}
	if last := got.Commits[got.Lines[3]]; strings.Trim(last.ID, "0") != "" || last.Author != "" {
		t.Errorf("not committed: %+v", last)
	}
	// From a folder below the repository it is named around that folder.
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(repo, "sub", "deep"), "x\n")
	if deep := blameOf(c, api.GitBlameRead{FilesAt: api.FilesAt{Root: filepath.Join(repo, "sub"), Path: "deep"}}); deep.Repo != ".." || !deep.NotTracked {
		t.Errorf("below: %+v", deep)
	}

	changed := got.Commits[got.Lines[1]]
	before := api.GitBlameRead{FilesAt: at, Commit: changed.Previous, Name: changed.PreviousName}
	var text api.GitBlameText
	c.must(api.MethodGitBlameText, before, &text)
	if changed.PreviousName != "old" || text.Text != "one\ntwo\nthree\n" {
		t.Fatalf("before %+v: %q", changed, text.Text)
	}
	old := blameOf(c, before)
	if first := old.Commits[old.Lines[1]]; first.Subject != "start" || first.Previous != "" {
		t.Errorf("the first version: %+v", first)
	}

	for _, bad := range []api.GitBlameRead{
		{FilesAt: at, Commit: "--all", Name: "old"},
		{FilesAt: at, Commit: "HEAD", Name: "old"},
		{FilesAt: at, Commit: changed.Previous, Name: "../a/old"},
		{FilesAt: at, Commit: changed.Previous, Name: "/etc/passwd"},
		{FilesAt: api.FilesAt{Root: dir, Path: "../x"}},
	} {
		c.wantCode(api.CodeInvalid, api.MethodGitBlame, bad)
		c.wantCode(api.CodeInvalid, api.MethodGitBlameText, bad)
	}
}

func TestGitBlameOfWhatHasNoLines(t *testing.T) {
	c, _, dir := gitSpace(t)
	repo := filepath.Join(dir, "a")
	put(t, filepath.Join(repo, "empty"), "")
	put(t, filepath.Join(repo, "binary"), "a\x00b\n")
	commitAll(t, repo, "odd")
	put(t, filepath.Join(repo, "fresh"), "new\n")
	for name, untracked := range map[string]bool{"a/empty": false, "a/binary": false, "a/fresh": true} {
		got := blameOf(c, api.GitBlameRead{FilesAt: api.FilesAt{Root: dir, Path: name}})
		if len(got.Lines) != 0 || got.NotTracked != untracked {
			t.Errorf("%s: %+v", name, got)
		}
	}
	put(t, filepath.Join(dir, "plain"), "x\n")
	c.wantCode(api.CodeInvalid, api.MethodGitBlame, api.GitBlameRead{FilesAt: api.FilesAt{Root: dir, Path: "plain"}})
	// Stopping what does not run does nothing.
	blameOf(c, api.GitBlameRead{FilesAt: api.FilesAt{Root: dir, Path: "a/kept"}, Stop: true})
}

func TestGitBlameOfAShallowCloneAndALongFile(t *testing.T) {
	c, _, dir := gitSpace(t)
	repo := filepath.Join(dir, "a")
	put(t, filepath.Join(repo, "long"), strings.Repeat("x\n", api.MaxBlameLines+5))
	commitAll(t, repo, "long")
	long := blameOf(c, api.GitBlameRead{FilesAt: api.FilesAt{Root: dir, Path: "a/long"}})
	if len(long.Lines) != api.MaxBlameLines || !long.Cut {
		t.Errorf("%d lines, cut %v", len(long.Lines), long.Cut)
	}
	gitAt(t, dir, "clone", "-q", "--depth", "1", "file://"+filepath.ToSlash(repo), "shallow")
	got := blameOf(c, api.GitBlameRead{FilesAt: api.FilesAt{Root: dir, Path: "shallow/kept"}})
	if first := got.Commits[0]; !got.Shallow || !first.Boundary || first.Previous != "" {
		t.Errorf("shallow: %+v", got)
	}
}
