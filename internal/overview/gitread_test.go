package overview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

// heldHost plays a git that writes outs, one in each run, and whose output is held open in the runs holds names, such
// as "1 2".
type heldHost struct {
	git.Host
	holds string
	outs  []string
	runs  []string
}

func held(holds string, outs ...string) *heldHost {
	return &heldHost{Host: githost.Local, holds: holds, outs: outs}
}

func (h *heldHost) Run(_ context.Context, c git.Call) (int, error) {
	h.runs = append(h.runs, strings.Join(c.Args, " "))
	n := len(h.runs)
	if _, err := io.WriteString(c.Stdout, h.outs[n-1]); err != nil {
		return 0, err
	}
	if slices.Contains(strings.Fields(h.holds), fmt.Sprint(n)) {
		return 0, git.ErrHeld
	}
	return 0, nil
}

const listing = "100644 blob aaaa\ta.go\x00100644 blob bbbb\tb.go\x00"

// readers are reading calls of each kind, with what git writes for them and how they show that it arrived once.
var readers = map[string]struct {
	out  string
	call func(ctx context.Context, h git.Host, dir string) (string, error)
	want string
}{
	"partial": {"value\n", func(ctx context.Context, h git.Host, dir string) (string, error) {
		return fmt.Sprint(partial(ctx, h, dir)), nil
	}, "true"},
	"head": {"abc\n", headCommit, "abc"},
	"files": {listing, func(ctx context.Context, h git.Host, dir string) (string, error) {
		files, err := commitFiles(ctx, h, dir, "HEAD")
		return fmt.Sprint(files), err
	}, "[{aaaa a.go} {bbbb b.go}]"},
}

func TestHeldOutputIsReadAgain(t *testing.T) {
	for name, r := range readers {
		t.Run(name, func(t *testing.T) {
			h := held("1", r.out[:len(r.out)/2], r.out)
			got, err := r.call(t.Context(), h, t.TempDir())
			if err != nil || got != r.want {
				t.Fatalf("got %q, %v, want %q", got, err, r.want)
			}
			if len(h.runs) != 2 || h.runs[0] != h.runs[1] {
				t.Fatalf("git ran as %q, want the same twice", h.runs)
			}
		})
	}
}

func TestOutputHeldForeverIsAnError(t *testing.T) {
	h := held("1 2 3", listing, listing, listing)
	if files, err := commitFiles(t.Context(), h, t.TempDir(), "HEAD"); !errors.Is(err, git.ErrHeld) {
		t.Fatalf("got %v, %v, want ErrHeld", files, err)
	}
	if len(h.runs) != 2 {
		t.Fatalf("git ran %d times, want 2", len(h.runs))
	}
}

func TestBlobsHandsEachContentOnce(t *testing.T) {
	answers := []string{"aaaa blob 3\none\n", "bbbb missing\n", "cccc blob 5\nthree\n"}
	all := strings.Join(answers, "")
	for _, c := range []struct {
		name  string
		holds string
		outs  []string
		runs  int
		fails bool
		want  []string
	}{
		{"nothing read", "1", []string{"", all}, 2, false, []string{"aaaa one", "cccc three"}},
		{"cut within a content", "1", []string{answers[0] + answers[1] + "cccc blob 5\nth", answers[2]}, 2, false, []string{"aaaa one", "cccc three"}},
		{"cut within a head", "1", []string{answers[0] + "bbbb mis", answers[1] + answers[2]}, 2, false, []string{"aaaa one", "cccc three"}},
		{"all read", "1", []string{all}, 1, false, []string{"aaaa one", "cccc three"}},
		{"all read in two held runs", "1 2 3", []string{answers[0], answers[1] + answers[2]}, 2, false, []string{"aaaa one", "cccc three"}},
		{"held twice", "1 2 3", []string{answers[0], answers[1], all}, 2, true, []string{"aaaa one"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := held(c.holds, c.outs...)
			var got []string
			err := blobs(t.Context(), h, t.TempDir(), []string{"aaaa", "bbbb", "cccc"}, 100, func(id string, data []byte) {
				got = append(got, id+" "+string(data))
			})
			if (err != nil) != c.fails || !slices.Equal(got, c.want) {
				t.Fatalf("got %q, %v, want %q, error %v", got, err, c.want, c.fails)
			}
			if len(h.runs) != c.runs {
				t.Fatalf("git ran as %q, want %d runs", h.runs, c.runs)
			}
		})
	}
}

func TestWeekly(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	at := func(days int) { t.Setenv("GIT_COMMITTER_DATE", now.AddDate(0, 0, -days).Format(time.RFC3339)) }
	r := newRepo(t)
	for _, days := range []int{100, 20, 8, 1, 0} { // the first is older than what is counted
		at(days)
		r.git("commit", "-q", "--allow-empty", "-m", "change")
	}
	got, err := weekly(t.Context(), githost.Local, r.dir, now, 12)
	want := []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 2}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("weekly = %v, %v, want %v", got, err, want)
	}
}
