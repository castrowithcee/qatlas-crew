package git_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

func TestTracker(t *testing.T) {
	main := newRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	gitIn(t, main, "worktree", "add", "-q", "-b", "side", linked)
	for name, dir := range map[string]string{"side": linked, "main": main} {
		t.Run(name, func(t *testing.T) {
			tracker := git.NewTracker(dir)
			want := func(w git.Tracking) {
				t.Helper()
				for range 2 { // also from memory
					if got, err := tracker.Read(context.Background()); err != nil || got != w {
						t.Errorf("got %+v %v, want %+v", got, err, w)
					}
				}
			}
			want(git.Tracking{Branch: name})
			base := name + "-base"
			gitIn(t, dir, "branch", base)
			gitIn(t, dir, "branch", "--set-upstream-to="+base)
			want(git.Tracking{Branch: name})
			write(t, dir, "a.txt", name+"\n")
			commit(t, dir, "second")
			want(git.Tracking{Branch: name, Ahead: 1})
			gitIn(t, dir, "branch", "-f", base, "HEAD")
			want(git.Tracking{Branch: name})
			gitIn(t, dir, "pack-refs", "--all")
			gitIn(t, dir, "update-ref", "refs/heads/"+name, "HEAD~1")
			want(git.Tracking{Branch: name, Behind: 1})
			gitIn(t, dir, "checkout", "-q", "-f", "--detach")
			head := gitIn(t, dir, "rev-parse", "--short=8", "HEAD")
			want(git.Tracking{Branch: head[:8], Detached: true})
		})
	}
}

func TestTrackerRunsGitOnlyAfterChanges(t *testing.T) {
	dir := newRepo(t)
	tracker := git.NewTracker(dir)
	want, err := tracker.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "a.txt", "more\n")
	path := t.TempDir()
	t.Run("same", func(t *testing.T) {
		t.Setenv("PATH", path) // no git there
		if got, err := tracker.Read(context.Background()); err != nil || got != want {
			t.Errorf("got %+v %v, want %+v", got, err, want)
		}
	})
	commit(t, dir, "second")
	t.Setenv("PATH", path)
	if _, err := tracker.Read(context.Background()); err == nil {
		t.Error("a new commit went unnoticed")
	}
}
