package git_test

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

func TestTrack(t *testing.T) {
	dir := newRepo(t)
	want := func(w git.Tracking) {
		t.Helper()
		got, err := git.Track(context.Background(), dir)
		if err != nil || got != w {
			t.Errorf("got %+v %v, want %+v", got, err, w)
		}
	}
	want(git.Tracking{Branch: "main"})
	gitIn(t, dir, "branch", "base")
	gitIn(t, dir, "branch", "--set-upstream-to=base")
	write(t, dir, "a.txt", "two\n")
	commit(t, dir, "second")
	want(git.Tracking{Branch: "main", Ahead: 1})
	gitIn(t, dir, "checkout", "-q", "--detach")
	head := gitIn(t, dir, "rev-parse", "--short=8", "HEAD")
	want(git.Tracking{Branch: head[:8], Detached: true})
}
