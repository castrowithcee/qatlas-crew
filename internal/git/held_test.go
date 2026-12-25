package git_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/git"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The test binary plays git where fakeDir names a folder, and there the process that holds the output of git open where
// fakeHold is set too.
const (
	fakeDir  = "QCREW_TEST_GIT"
	fakeHold = "QCREW_TEST_GIT_HOLD"
)

func TestMain(m *testing.M) {
	switch dir := os.Getenv(fakeDir); {
	case dir == "":
		os.Exit(m.Run())
	case os.Getenv(fakeHold) != "":
		hold(dir)
	default:
		if err := playGit(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
	}
}

// hold keeps its standard output and error open until the test is over.
func hold(dir string) {
	_ = os.WriteFile(filepath.Join(dir, "held-"+strconv.Itoa(os.Getpid())), nil, 0o600)
	testutil.Wait(time.Minute, func() bool {
		_, err := os.Stat(filepath.Join(dir, "release"))
		return err == nil
	})
}

// playGit writes what the file for this run holds and ends with 0. In the runs the file "holds" names, it
// leaves a process behind that holds the output open.
func playGit(dir string) error {
	runs, err := os.OpenFile(filepath.Join(dir, "runs"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	in, _ := io.ReadAll(os.Stdin)
	_, err = fmt.Fprintf(runs, "%q\n", strings.Join(os.Args[1:], " ")+"\n"+string(in))
	_ = runs.Close()
	if err != nil {
		return err
	}
	n := len(readRuns(dir))
	out, err := os.ReadFile(filepath.Join(dir, "out-"+strconv.Itoa(n)))
	if err != nil {
		return err
	}
	holds, err := os.ReadFile(filepath.Join(dir, "holds"))
	if err != nil {
		return err
	}
	if slices.Contains(strings.Fields(string(holds)), strconv.Itoa(n)) {
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), fakeHold+"=1")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			return err
		}
	}
	_, err = os.Stdout.Write(out)
	return err
}

// readRuns returns the arguments and the input of each run of the fake git.
func readRuns(dir string) []string {
	data, _ := os.ReadFile(filepath.Join(dir, "runs"))
	var runs []string
	for line := range strings.Lines(string(data)) {
		run, _ := strconv.Unquote(strings.TrimSpace(line))
		runs = append(runs, run)
	}
	return runs
}

// fakeGit puts a git first in the path that writes outs, one in each run, and whose output another process holds open
// in the runs holds names, such as "1 2".
func fakeGit(t *testing.T, holds string, outs ...string) (dir string) {
	t.Helper()
	git.ShortDelay(t, 500*time.Millisecond)
	dir = t.TempDir()
	name := "git"
	if runtime.GOOS == "windows" {
		name = "git.exe"
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), program, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "holds", holds)
	for i, out := range outs {
		write(t, dir, "out-"+strconv.Itoa(i+1), out)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(fakeDir, dir)
	t.Setenv("GIT_SSH_COMMAND", "ssh") // spares act a reading call of its own
	t.Cleanup(func() { endHolders(t, dir) })
	return dir
}

// endHolders ends the processes that hold an output open and waits until none is left.
func endHolders(t *testing.T, dir string) {
	t.Helper()
	write(t, dir, "release", "")
	held, err := filepath.Glob(filepath.Join(dir, "held-*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range held {
		pid, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(path), "held-"))
		if err != nil {
			t.Fatal(err)
		}
		testutil.WaitFor(t, 30*time.Second, "the end of the process that held the output", func() bool { return !testutil.Alive(pid) })
	}
}

const (
	tree = "100644 blob aaaa\ta.go\x00100644 blob bbbb\tb.go\x00"
	diff = "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-one\n+two\n"
)

// readers are reading calls of each kind, with what git writes for them and how they show that it arrived once.
var readers = map[string]struct {
	out  string
	call func(ctx context.Context, dir string) (string, error)
	want string
}{
	"run": {"value\n", func(ctx context.Context, dir string) (string, error) {
		partial := git.Partial(ctx, dir)
		return strconv.FormatBool(partial), nil
	}, "true"},
	"head": {"abc\n", git.HeadCommit, "abc"},
	"files": {tree, func(ctx context.Context, dir string) (string, error) {
		files, err := git.Files(ctx, dir, "HEAD")
		return fmt.Sprint(files), err
	}, "[{aaaa a.go} {bbbb b.go}]"},
}

func TestHeldOutputIsReadAgain(t *testing.T) {
	for name, r := range readers {
		t.Run(name, func(t *testing.T) {
			dir := fakeGit(t, "1", r.out[:len(r.out)/2], r.out)
			got, err := r.call(t.Context(), dir)
			if err != nil || got != r.want {
				t.Fatalf("got %q, %v, want %q", got, err, r.want)
			}
			if runs := readRuns(dir); len(runs) != 2 || runs[0] != runs[1] {
				t.Fatalf("git ran as %q, want the same twice", runs)
			}
		})
	}
}

func TestHeldDiffIsReadAgain(t *testing.T) {
	// The first run asks for the filters in the configuration.
	dir := fakeGit(t, "1 3", "", "", diff[:len(diff)-5], diff)
	d, err := git.Compare(t.Context(), dir, git.Change{Path: "a.txt", Tree: git.Modified}, false)
	if err != nil || len(d.Hunks) != 1 || len(d.Hunks[0].Lines) != 2 {
		t.Fatalf("got %+v, %v, want one hunk of two lines", d, err)
	}
}

func TestOutputHeldForeverIsAnError(t *testing.T) {
	dir := fakeGit(t, "1 2 3", tree, tree, tree)
	if files, err := git.Files(t.Context(), dir, "HEAD"); err == nil {
		t.Fatalf("got %v, want an error", files)
	}
	if runs := readRuns(dir); len(runs) != 2 {
		t.Fatalf("git ran %d times, want 2", len(runs))
	}
}

func TestChangeWithHeldOutputRunsOnce(t *testing.T) {
	for name, c := range map[string]struct {
		// before are the reading runs that come first.
		before int
		verb   string
		call   func(ctx context.Context, dir string) error
	}{
		"stage": {0, "add", func(ctx context.Context, dir string) error {
			return git.Stage(ctx, dir, []git.Change{{Path: "a.txt", Tree: git.Modified}})
		}},
		"commit": {0, "commit", func(ctx context.Context, dir string) error {
			said, err := git.Commit(ctx, dir, "message", nil)
			if err == nil && said != "origin\n" {
				t.Errorf("git said %q", said)
			}
			return err
		}},
		"fetch": {1, "fetch", func(ctx context.Context, dir string) error { return git.Fetch(ctx, dir, git.Report{}) }},
	} {
		t.Run(name, func(t *testing.T) {
			dir := fakeGit(t, strconv.Itoa(c.before+1), "origin\n", "origin\n", "origin\n")
			if err := c.call(t.Context(), dir); err != nil {
				t.Fatal(err)
			}
			if runs := readRuns(dir); len(runs) != c.before+1 || !strings.Contains(runs[c.before], c.verb) {
				t.Fatalf("git ran as %q, want one %s", runs, name)
			}
		})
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
			dir := fakeGit(t, c.holds, c.outs...)
			var got []string
			err := git.Blobs(t.Context(), dir, []string{"aaaa", "bbbb", "cccc"}, 100, func(id string, data []byte) {
				got = append(got, id+" "+string(data))
			})
			if (err != nil) != c.fails || !slices.Equal(got, c.want) {
				t.Fatalf("got %q, %v, want %q, error %v", got, err, c.want, c.fails)
			}
			if runs := readRuns(dir); len(runs) != c.runs {
				t.Fatalf("git ran as %q, want %d runs", runs, c.runs)
			}
		})
	}
}
