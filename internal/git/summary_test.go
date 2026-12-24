package git_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/git"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestSummary(t *testing.T) {
	dir := newRepo(t)
	gitIn(t, dir, "config", "core.autocrlf", "false")
	counter := git.NewCounter(dir)
	t.Cleanup(counter.Close)
	want := func(w git.Summary) {
		t.Helper()
		var got git.Summary
		var err error
		read := func() bool {
			got, err = counter.Read(context.Background())
			return err == nil && got == w
		}
		// Windows reports a change late, and until then the counter repeats what it knows. The wait is shorter than
		// keepSettings, after which it would read again without a report.
		if !testutil.Wait(20*time.Second, read) || !read() { // once more with the lines from memory
			t.Fatalf("got %+v %v, want %+v", got, err, w)
		}
	}
	want(git.Summary{Branch: "main"})
	write(t, dir, "a.txt", "two\nthree\n")
	want(git.Summary{Branch: "main", Files: 1, Added: 2, Removed: 1})
	gitIn(t, dir, "add", "a.txt")
	want(git.Summary{Branch: "main", Files: 1, Added: 2, Removed: 1})
	write(t, dir, "new.txt", "a\nb")
	write(t, dir, "bin", "a\x00b\n")
	want(git.Summary{Branch: "main", Files: 3, Added: 4, Removed: 1})
	write(t, dir, "new.txt", "a\nb\nc\n")
	want(git.Summary{Branch: "main", Files: 3, Added: 5, Removed: 1})
	gitIn(t, dir, "add", "-A")
	commit(t, dir, "second")
	want(git.Summary{Branch: "main"})
	gitIn(t, dir, "mv", "new.txt", "moved.txt")
	want(git.Summary{Branch: "main", Files: 1})
}

func TestSummaryOfTheHead(t *testing.T) {
	main := newRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	gitIn(t, main, "worktree", "add", "-q", "-b", "side", linked)
	want := func(w git.Summary) {
		t.Helper()
		if got, err := git.Brief(context.Background(), linked); err != nil || got != w {
			t.Errorf("got %+v %v, want %+v", got, err, w)
		}
	}
	want(git.Summary{Branch: "side"})
	gitIn(t, linked, "branch", "base")
	gitIn(t, linked, "branch", "--set-upstream-to=base")
	want(git.Summary{Branch: "side", Upstream: true})
	write(t, linked, "a.txt", "side\n")
	commit(t, linked, "second")
	want(git.Summary{Branch: "side", Upstream: true, Ahead: 1})
	gitIn(t, linked, "branch", "-D", "base")
	want(git.Summary{Branch: "side"}) // a gone upstream is none
	gitIn(t, linked, "checkout", "-q", "--detach")
	head := gitIn(t, linked, "rev-parse", "--short=8", "HEAD")
	want(git.Summary{Branch: head[:8], Detached: true})
}

func TestSummaryWithoutCommit(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "core.autocrlf", "false")
	write(t, dir, "staged.txt", "one\ntwo\n")
	gitIn(t, dir, "add", "staged.txt")
	write(t, dir, "staged.txt", "one\ntwo\nthree\n")
	write(t, dir, "new.txt", "x\n")
	counter := git.NewCounter(dir)
	t.Cleanup(counter.Close)
	got, err := counter.Read(context.Background())
	if want := (git.Summary{Branch: "main", Files: 2, Added: 4}); err != nil || got != want {
		t.Errorf("got %+v %v, want %+v", got, err, want)
	}
}
