package server

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// opened records the files that measuring reads.
type opened struct {
	mu    sync.Mutex
	names []string
}

func (o *opened) take() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	names := o.names
	o.names = nil
	slices.Sort(names)
	return slices.Compact(names) // a look may come while a test still writes the file
}

type openedHost struct {
	git.Host
	o *opened
}

func (h openedHost) Files() fsys.FS { return openedFiles{h.Host.Files(), h.o} }

type openedFiles struct {
	fsys.FS
	o *opened
}

func (f openedFiles) Open(ctx context.Context, name string) (fsys.File, error) {
	f.o.mu.Lock()
	f.o.names = append(f.o.names, filepath.Base(name))
	f.o.mu.Unlock()
	return f.FS.Open(ctx, name)
}

// largeSpace is a space of a server with its own shared limits, which looks for long files all the time.
func largeSpace(t *testing.T, dir string) (c *testClient, at api.OverviewLargeRead, limits string, read *opened) {
	t.Helper()
	read = &opened{}
	before := largeHost
	t.Cleanup(func() { largeHost = before }) // runs after the server has ended
	largeHost = func(h git.Host) git.Host { return openedHost{h, read} }
	limits = filepath.Join(t.TempDir(), "limits.yaml")
	put(t, limits, "limits:\n  lines-code: 5\n  func-lines: 3\n")
	cache := t.TempDir()
	s := startServerWithOptions(t, func(o *Options) {
		o.CacheDir, o.LimitsFile, o.LargeEvery = cache, limits, 20*time.Millisecond
	})
	c = s.connect(proto.CapScreenDelta, proto.CapLargeFiles)
	var st api.State
	c.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, &st)
	at.Space = c.space(api.Launch{Dir: dir}).Space
	return c, at, limits, read
}

func shortFile(n int) string { return "package a\n" + strings.Repeat("// c\n", n-1) }

func askLarge(c *testClient, at api.OverviewLargeRead) (out api.OverviewLarge) {
	c.t.Helper()
	c.must(api.MethodOverviewLarge, at, &out)
	return out
}

func wantNews(c *testClient, want func(api.OverviewLargeNews) bool) {
	c.t.Helper()
	c.waitEvent(api.EventLargeFiles, func(e api.Event) bool { return e.Large != nil && want(*e.Large) })
}

// largeRepo is a space with the repository "a" of two short files.
func largeRepo(t *testing.T) (c *testClient, at api.OverviewLargeRead, repo, limits string, read *opened) {
	t.Helper()
	dir := t.TempDir()
	repo = filepath.Join(dir, "a")
	gitAt(t, repo, "init", "-q", "-b", "main")
	put(t, filepath.Join(repo, "x.go"), shortFile(3))
	put(t, filepath.Join(repo, "y.go"), shortFile(2))
	commitAll(t, repo, "code")
	c, at, limits, read = largeSpace(t, dir)
	at.Repo = "a"
	return c, at, repo, limits, read
}

const withFunction = "package a\n\nfunc F() {\n\t_ = 1\n\t_ = 2\n}\n"

func TestLargeFilesReadOnlyWhatChanged(t *testing.T) {
	c, at, repo, _, read := largeRepo(t)
	if got := askLarge(c, at); got.Files != 0 || got.Functions != 0 || got.AllFiles != 2 || len(got.Entries) != 0 {
		t.Fatalf("nothing over: %+v", got)
	}
	if got := read.take(); !slices.Equal(got, []string{"x.go", "y.go"}) {
		t.Fatalf("first read %v", got)
	}
	time.Sleep(100 * time.Millisecond) // several looks
	askLarge(c, at)
	if got := read.take(); len(got) != 0 {
		t.Fatalf("read without a change: %v", got)
	}
	// An uncommitted change is told of, and only that file is read.
	put(t, filepath.Join(repo, "x.go"), withFunction)
	wantNews(c, func(n api.OverviewLargeNews) bool { return n.Repo == "a" && n.Files == 1 && n.Functions == 1 })
	if got := read.take(); !slices.Equal(got, []string{"x.go"}) {
		t.Fatalf("after a change read %v", got)
	}
}

func TestLargeFilesEntries(t *testing.T) {
	c, at, repo, _, _ := largeRepo(t)
	put(t, filepath.Join(repo, "x.go"), withFunction)
	got := askLarge(c, at)
	if got.Files != 1 || got.Functions != 1 || len(got.Entries) != 2 {
		t.Fatalf("one file over: %+v", got)
	}
	file := got.Entries[0]
	if file.Path != "x.go" || file.Lines != 6 || file.Chars == 0 || file.Tokens == 0 || file.MaxLines != 5 ||
		file.Text != "- x.go: 6 lines, "+strconv.Itoa(file.Chars)+" characters (limit 5)" ||
		!slices.Equal(file.Over, []api.OverviewLargeExcess{{Rule: "lines-code", Value: 6, Limit: 5}}) {
		t.Errorf("file: %+v", file)
	}
}

func TestLargeFilesFunctionEntry(t *testing.T) {
	c, at, repo, _, _ := largeRepo(t)
	put(t, filepath.Join(repo, "x.go"), withFunction)
	got := askLarge(c, at)
	if len(got.Entries) != 2 {
		t.Fatalf("%+v", got)
	}
	fn := got.Entries[1]
	if fn.Function != "F" || fn.Line != 3 || fn.Lines != 4 || fn.Complexity != 1 || fn.MaxLines != 3 ||
		fn.MaxComplexity != 15 || fn.Text != "- x.go: F: 4 lines, complexity 1 (limit 3)" {
		t.Errorf("function: %+v", fn)
	}
}

func TestLargeFilesEveryEntry(t *testing.T) {
	c, at, repo, _, _ := largeRepo(t)
	put(t, filepath.Join(repo, "x.go"), withFunction)
	got := askLarge(c, at)
	every := at
	every.All = api.LargeAllFiles
	all := askLarge(c, every)
	if len(all.Entries) != 2 || all.Entries[1].Path != "y.go" || all.Entries[1].MaxLines != 5 ||
		all.Entries[1].Text != "- y.go: 2 lines, 15 characters" || all.Revision != got.Revision {
		t.Errorf("all files: %+v", all)
	}
	every.All = api.LargeAllFunctions
	if all := askLarge(c, every); len(all.Entries) != 1 || all.Entries[0].Function != "F" {
		t.Errorf("all functions: %+v", all)
	}
}

func TestLargeFilesManyAndSwitchedOff(t *testing.T) {
	c, at, repo, limits, read := largeRepo(t)
	askLarge(c, at)
	for _, name := range []string{"m1.go", "m2.go", "m3.go"} {
		put(t, filepath.Join(repo, name), shortFile(9))
	}
	wantNews(c, func(n api.OverviewLargeNews) bool { return n.Files == 3 })
	// Switched off, nothing is measured.
	put(t, limits, "display: false\n")
	wantNews(c, func(n api.OverviewLargeNews) bool { return n.Off })
	read.take()
	put(t, filepath.Join(repo, "y.go"), shortFile(30))
	if got := askLarge(c, at); !got.Off || got.Files != 0 {
		t.Errorf("off: %+v", got)
	}
	if got := read.take(); len(got) != 0 {
		t.Errorf("read while off: %v", got)
	}
}

func TestLargeFilesOfAWorktree(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "a")
	gitAt(t, repo, "init", "-q", "-b", "main")
	put(t, filepath.Join(repo, "x.go"), shortFile(3))
	commitAll(t, repo, "code")
	gitAt(t, repo, "worktree", "add", "-q", filepath.Join(dir, "w"))
	put(t, filepath.Join(dir, "w", "x.go"), shortFile(9))
	c, at, limits, _ := largeSpace(t, dir)
	at.Repo = "a"
	if got := askLarge(c, at); got.Files != 0 {
		t.Errorf("main: %+v", got)
	}
	at.Repo = "w"
	if got := askLarge(c, at); got.Files != 1 {
		t.Errorf("worktree: %+v", got)
	}
	// The limits of the project are those of its worktrees.
	real, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(limits)
	if err != nil {
		t.Fatal(err)
	}
	put(t, limits, string(data)+"projects:\n  '"+fsys.ParsePath(real)+"':\n    limits:\n      lines-code: 100\n")
	if got := askLarge(c, at); got.Files != 0 {
		t.Errorf("limit of the project: %+v", got)
	}
}

func TestLargeFilesOfAFolderWithoutGit(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "x.go"), shortFile(3))
	c, at, _, read := largeSpace(t, dir)
	if got := askLarge(c, at); got.Files != 0 || got.AllFiles != 1 {
		t.Fatalf("%+v", got)
	}
	read.take()
	time.Sleep(100 * time.Millisecond)
	if got := read.take(); len(got) != 0 {
		t.Fatalf("read without a change: %v", got)
	}
	put(t, filepath.Join(dir, "y.go"), shortFile(9))
	wantNews(c, func(n api.OverviewLargeNews) bool { return n.Files == 1 })
	if got := read.take(); !slices.Equal(got, []string{"y.go"}) {
		t.Fatalf("after a change read %v", got)
	}
}
