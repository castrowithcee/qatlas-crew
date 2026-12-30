package scenario

import (
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// sshSource makes a repository with two commits on the other machine and returns their ids.
func sshSource(c *sshClient, far *machine) (dir, first, second string) {
	dir = filepath.Join(far.root, "source")
	far.write("source/a.txt", []byte("one\n"))
	git := func(args ...string) string {
		return strings.TrimSpace(runTool(c.t, "git", append([]string{"-C", dir, "-c", "user.name=Test",
			"-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false",
			"-c", "core.hooksPath=none"}, args...)...))
	}
	git("init", "-q", "-b", "main")
	git("add", "a.txt")
	git("commit", "-q", "-m", "first")
	first = git("rev-parse", "HEAD")
	far.write("source/a.txt", []byte("one\ntwo\n"))
	git("commit", "-q", "-am", "second")
	return dir, first, git("rev-parse", "HEAD")
}

// sshGit clones over the sshd of the test, as git takes no address without a network protocol, and then reads the clone.
func sshGit(c *sshClient, far *machine) {
	t := c.t
	source, first, second := sshSource(c, far)
	far.write("clones/.keep", nil)
	into := filepath.Join(far.root, "clones")
	path := filepath.ToSlash(source)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	var started api.GitStarted
	c.call(api.MethodGitClone, api.GitClone{Address: "ssh://far" + path, Dir: into, Name: "copy"}, &started)
	var job api.GitJob
	var said []string
	c.wait("the clone", func() bool {
		job = api.GitJob{}
		c.call(api.MethodGitJobRead, api.GitJobRead{Job: started.Job, From: len(said)}, &job)
		said = append(said, job.Lines...)
		return job.Done
	})
	if job.Failed || job.Space == "" {
		t.Fatalf("clone: %+v\n%s", job, strings.Join(said, "\n"))
	}
	clone := filepath.Join(into, "copy")
	if got := strings.TrimSpace(runTool(t, "git", "-C", clone, "rev-parse", "HEAD")); got != second {
		t.Errorf("the clone is at %s, want %s", got, second)
	}

	var blame api.GitBlame
	c.call(api.MethodGitBlame, api.GitBlameRead{FilesAt: api.FilesAt{Root: clone, Path: "a.txt"}}, &blame)
	var lines []string
	for _, at := range blame.Lines {
		lines = append(lines, blame.Commits[at].ID)
	}
	if strings.Join(lines, " ") != first+" "+second {
		t.Errorf("blame: %+v", blame)
	}

	var diff api.GitCompare
	c.call(api.MethodGitCompare, api.GitCompareRead{GitAt: api.GitAt{Space: job.Space}, Old: first, New: second}, &diff)
	if len(diff.Files) != 1 || diff.Files[0].Path != "a.txt" || diff.Added != 1 || diff.Removed != 0 {
		t.Errorf("compare: %+v", diff)
	}
}
