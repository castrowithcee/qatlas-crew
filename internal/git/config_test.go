package git_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

// TestCounterSeesNewFilter covers a filter that shows up after the configuration was read and kept.
func TestCounterSeesNewFilter(t *testing.T) {
	for _, file := range []string{"config", "included"} {
		t.Run(file, func(t *testing.T) {
			dir := newRepo(t)
			marks := t.TempDir()
			spy := script(t, t.TempDir(), "clean", `touch "`+filepath.ToSlash(marks)+`/clean"; cat`)
			write(t, dir, ".gitattributes", "*.txt filter=spy\n")
			gitIn(t, dir, "config", "include.path", "included") // not there yet
			counter := git.NewCounter(dir)
			t.Cleanup(counter.Close)
			read := func() {
				t.Helper()
				if _, err := counter.Read(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			read()
			read()
			gitIn(t, dir, "config", "--file", filepath.Join(".git", file), "filter.spy.clean", spy)
			write(t, dir, "a.txt", "two\n") // as long as before, so only the content tells
			read()
			if got := marked(t, marks); len(got) != 0 {
				t.Errorf("reading ran %q", got)
			}
			gitIn(t, dir, "status")
			if got := marked(t, marks); len(got) == 0 {
				t.Error("control: plain git did not run the filter")
			}
		})
	}
}

// processes counts the git processes that wrote into the trace.
func processes(t *testing.T, trace string) (n int) {
	t.Helper()
	f, err := os.Open(trace)
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var e struct{ Event, Sid string }
		if json.Unmarshal(lines.Bytes(), &e) == nil && e.Event == "version" && !strings.Contains(e.Sid, "/") {
			n++
		}
	}
	return n
}

func TestCounterRunsAtMostOneGitWithoutAChange(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "new.txt", "a\n")
	gitIn(t, dir, "config", "include.path", "included")
	counter := git.NewCounter(dir)
	t.Cleanup(counter.Close)
	read := func() {
		t.Helper()
		if _, err := counter.Read(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	read()
	read() // the first one learns which files to watch
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE2_EVENT", trace)
	for range 3 {
		read()
	}
	if got := processes(t, trace); got > 3 {
		t.Errorf("%d git processes for 3 reads", got)
	}
}
