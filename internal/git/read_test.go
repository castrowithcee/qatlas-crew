package git_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

var ctx = context.Background()

func paths(w git.Work) []string {
	var all []string
	for _, c := range w.Changes {
		all = append(all, c.Path)
	}
	return all
}

func TestStatus(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "a.txt", "two\n")
	write(t, dir, "new.txt", "x\n")
	write(t, dir, "staged.txt", "y\n")
	gitIn(t, dir, "add", "staged.txt")
	w, err := git.Status(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if w.Branch != "main" || w.Detached || w.Commit == "" || w.Merging {
		t.Errorf("head = %+v", w)
	}
	want := []git.Change{
		{Path: "a.txt", Tree: git.Modified},
		{Path: "new.txt", Untracked: true},
		{Path: "staged.txt", Index: git.Added},
	}
	if len(w.Changes) != len(want) {
		t.Fatalf("changes = %+v", w.Changes)
	}
	for i, c := range w.Changes {
		if c != want[i] {
			t.Errorf("change %d = %+v, want %+v", i, c, want[i])
		}
	}
	if !w.Changes[0].Open() || w.Changes[0].Staged() || !w.Changes[2].Staged() {
		t.Error("Open or Staged is wrong")
	}
}

func TestStatusAheadBehindAndDetached(t *testing.T) {
	dir := newRepo(t)
	remote := t.TempDir()
	gitIn(t, remote, "init", "-q", "--bare", "-b", "main")
	gitIn(t, dir, "remote", "add", "origin", remote)
	gitIn(t, dir, "push", "-q", "-u", "origin", "main")
	write(t, dir, "b.txt", "b\n")
	commit(t, dir, "second")
	w, err := git.Status(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if w.Upstream != "origin/main" || w.Ahead != 1 || w.Behind != 0 {
		t.Errorf("upstream = %q +%d -%d", w.Upstream, w.Ahead, w.Behind)
	}
	gitIn(t, dir, "checkout", "-q", "--detach")
	if w, _ = git.Status(ctx, dir); !w.Detached || len(w.Branch) != 8 {
		t.Errorf("detached = %+v", w)
	}
	if head, err := git.Head(ctx, dir); err != nil || head != w.Branch {
		t.Errorf("Head = %q, %v", head, err)
	}
}

func TestStatusRename(t *testing.T) {
	dir := newRepo(t)
	gitIn(t, dir, "mv", "a.txt", "b.txt")
	w, err := git.Status(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Changes) != 1 || w.Changes[0].Path != "b.txt" || w.Changes[0].From != "a.txt" || w.Changes[0].Index != git.Renamed {
		t.Errorf("changes = %+v", w.Changes)
	}
}

func TestStatusNotARepo(t *testing.T) {
	isolate(t)
	_, err := git.Status(ctx, t.TempDir())
	var refused *git.Error
	if !errors.As(err, &refused) {
		t.Errorf("err = %v, want *git.Error", err)
	}
}

func TestMissingFolder(t *testing.T) {
	isolate(t)
	_, err := git.Status(ctx, filepath.Join(t.TempDir(), "gone"))
	if err == nil || errors.Is(err, git.ErrMissing) {
		t.Errorf("err = %v, want a missing folder, not a missing git", err)
	}
}

func TestMissingGit(t *testing.T) {
	isolate(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := git.Status(ctx, t.TempDir()); !errors.Is(err, git.ErrMissing) {
		t.Errorf("err = %v, want ErrMissing", err)
	}
}

func TestCancel(t *testing.T) {
	dir := newRepo(t)
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := git.Status(c, dir); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// checkNames makes the files named, and has the reading side find, compare and list all of them.
func checkNames(t *testing.T, names []string) {
	t.Helper()
	dir := newRepo(t)
	for _, name := range names {
		write(t, dir, name, "base\n")
	}
	commit(t, dir, "names")
	for _, name := range names {
		write(t, dir, name, "changed\n")
		write(t, dir, "u-"+name, "untracked\n")
	}
	w, err := git.Status(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Changes) != 2*len(names) {
		t.Fatalf("status = %q, want %d changes", paths(w), 2*len(names))
	}
	for _, c := range w.Changes {
		if d, err := git.Compare(ctx, dir, c, false); err != nil || len(d.Hunks) != 1 {
			t.Errorf("Compare %q = %+v, %v", c.Path, d, err)
		}
	}
	for _, name := range names {
		if got := paths(w); !slices.Contains(got, name) {
			t.Errorf("status lacks %q in %q", name, got)
		}
	}
	commit(t, dir, "changed")
	files, err := git.Touched(ctx, dir, "HEAD", "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if d, err := git.CompareCommit(ctx, dir, "HEAD", "HEAD~1", f); err != nil || len(d.Hunks) != 1 {
			t.Errorf("CompareCommit %q = %+v, %v", f.Path, d, err)
		}
	}
}

func TestNamesWithSpacesAndUmlauts(t *testing.T) {
	names := []string{"with space.txt", "größe ä.txt", "-dash.txt", "[glob].txt"}
	if runtime.GOOS != "windows" {
		// Windows allows neither a quote nor an asterisk in a file name.
		names = append(names, "quote\"d.txt", "star*.txt")
	}
	checkNames(t, names)
}

func TestNameWithLineBreak(t *testing.T) {
	skipWithoutNewlineNames(t)
	checkNames(t, []string{"line\nbreak.txt"})
}

func TestBranchesAheadBehind(t *testing.T) {
	dir := newRepo(t)
	remote := t.TempDir()
	gitIn(t, remote, "init", "-q", "--bare", "-b", "main")
	gitIn(t, dir, "remote", "add", "origin", remote)
	gitIn(t, dir, "push", "-q", "-u", "origin", "main")
	gitIn(t, dir, "branch", "topic")
	gitIn(t, dir, "branch", "lone")
	gitIn(t, dir, "push", "-q", "-u", "origin", "topic")
	gitIn(t, dir, "checkout", "-q", "topic")
	write(t, dir, "t.txt", "t\n")
	commit(t, dir, "t1")
	write(t, dir, "t.txt", "t2\n")
	commit(t, dir, "t2")
	gitIn(t, dir, "checkout", "-q", "main")
	gitIn(t, dir, "reset", "-q", "--hard", "HEAD")
	other := t.TempDir()
	gitIn(t, other, "clone", "-q", remote, ".")
	gitIn(t, other, "config", "user.name", "Tester")
	gitIn(t, other, "config", "user.email", "tester@example.invalid")
	write(t, other, "r.txt", "r\n")
	commit(t, other, "r1")
	gitIn(t, other, "push", "-q", "origin", "main")
	gitIn(t, dir, "fetch", "-q")
	gitIn(t, dir, "push", "-q", "origin", "--delete", "topic")
	gitIn(t, dir, "fetch", "-q", "--prune")

	all, err := git.Branches(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]git.Branch{}
	for _, b := range all {
		by[b.Name] = b
	}
	if b := by["main"]; !b.Current || b.Behind != 1 || b.Ahead != 0 || b.Upstream != "origin/main" {
		t.Errorf("main = %+v", b)
	}
	if b := by["topic"]; !b.Gone {
		t.Errorf("topic = %+v, want gone", b)
	}
	if b := by["lone"]; b.Upstream != "" || b.Ahead != 0 {
		t.Errorf("lone = %+v", b)
	}
	if b := by["origin/main"]; !b.Remote || b.Local != "main" {
		t.Errorf("origin/main = %+v", b)
	}
	if _, ok := by["origin/HEAD"]; ok {
		t.Error("origin/HEAD is listed")
	}
}

func TestBranchAhead(t *testing.T) {
	dir := newRepo(t)
	remote := t.TempDir()
	gitIn(t, remote, "init", "-q", "--bare", "-b", "main")
	gitIn(t, dir, "remote", "add", "origin", remote)
	gitIn(t, dir, "push", "-q", "-u", "origin", "main")
	write(t, dir, "x.txt", "x\n")
	commit(t, dir, "x")
	all, err := git.Branches(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range all {
		if b.Name == "main" && (b.Ahead != 1 || b.Behind != 0 || b.Subject != "x") {
			t.Errorf("main = %+v", b)
		}
	}
}

func TestLogAndCommit(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "a.txt", "one\ntwo\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "second line\n\nbody text\nmore")
	all, err := git.Log(ctx, dir, "", "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Subject != "second line" || all[0].Body != "body text\nmore" || all[0].Parent != all[1].ID ||
		all[1].Parent != "" || all[0].Author != "Tester" || all[0].Merge {
		t.Fatalf("log = %+v", all)
	}
	if page, _ := git.Log(ctx, dir, "", "", 1, 10); len(page) != 1 || page[0].ID != all[1].ID {
		t.Errorf("skip = %+v", page)
	}
	checkCommit(t, dir, all)
}

func TestLogTellsBranchesOfARemoteApart(t *testing.T) {
	dir := newRepo(t)
	gitIn(t, dir, "config", "log.decorate", "short")
	gitIn(t, dir, "branch", "feat/origin")
	gitIn(t, dir, "tag", "v1")
	gitIn(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	all, err := git.Log(ctx, dir, "", "", 0, 1)
	if err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	if got, want := all[0].Refs, "HEAD -> main, tag: v1, origin/main, feat/origin"; got != want {
		t.Errorf("refs = %q, want %q", got, want)
	}
	if !slices.Equal(all[0].Remotes, []string{"origin/main"}) {
		t.Errorf("remotes = %q", all[0].Remotes)
	}
}

func checkCommit(t *testing.T, dir string, all []git.LogEntry) {
	t.Helper()
	files, err := git.Touched(ctx, dir, all[0].ID, all[0].Parent)
	if err != nil || len(files) != 1 || files[0].Path != "a.txt" || files[0].Index != git.Modified {
		t.Fatalf("touched = %+v, %v", files, err)
	}
	d, err := git.CompareCommit(ctx, dir, all[0].ID, all[0].Parent, files[0])
	if err != nil || len(d.Hunks) != 1 || d.Hunks[0].Lines[len(d.Hunks[0].Lines)-1] != (git.Line{Sign: '+', Text: "two"}) {
		t.Errorf("diff = %+v, %v", d, err)
	}
	// The first commit has no parent: all of it is new.
	if first, err := git.Touched(ctx, dir, all[1].ID, ""); err != nil || len(first) != 1 || first[0].Index != git.Added {
		t.Errorf("first = %+v, %v", first, err)
	}
}

func TestCompareForms(t *testing.T) {
	dir := newRepo(t)
	write(t, dir, "a.txt", "one\nmore")
	gitIn(t, dir, "add", "a.txt")
	write(t, dir, "a.txt", "one\nmore\nlast")
	write(t, dir, "bin.dat", "a\x00b")
	w, _ := git.Status(ctx, dir)
	by := map[string]git.Change{}
	for _, c := range w.Changes {
		by[c.Path] = c
	}
	staged, err := git.Compare(ctx, dir, by["a.txt"], true)
	if err != nil || len(staged.Hunks) != 1 || !staged.Hunks[0].Lines[len(staged.Hunks[0].Lines)-1].NoBreak {
		t.Errorf("staged = %+v, %v", staged, err)
	}
	open, err := git.Compare(ctx, dir, by["a.txt"], false)
	if err != nil || len(open.Hunks) != 1 {
		t.Errorf("open = %+v, %v", open, err)
	}
	bin, err := git.Compare(ctx, dir, by["bin.dat"], false)
	if err != nil || !bin.Binary {
		t.Errorf("binary = %+v, %v", bin, err)
	}
}

func TestCompareCut(t *testing.T) {
	dir := newRepo(t)
	big := make([]byte, 0, 6<<20)
	for len(big) < 6<<20 {
		big = append(big, "a line of some length to fill the diff\n"...)
	}
	write(t, dir, "big.txt", string(big))
	d, err := git.Compare(ctx, dir, git.Change{Path: "big.txt", Untracked: true}, false)
	if err != nil || !d.Cut || len(d.Hunks) == 0 {
		t.Errorf("cut = %v, %d hunks, %v", d.Cut, len(d.Hunks), err)
	}
}

func TestRepos(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	make := func(rel string) string {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	gitIn(t, make("."), "init", "-q")
	gitIn(t, make("one"), "init", "-q")
	gitIn(t, make("group/two"), "init", "-q")
	gitIn(t, make(".hidden/three"), "init", "-q")
	gitIn(t, make("node_modules/four"), "init", "-q")
	gitIn(t, make("a/b/c/d/five"), "init", "-q")
	make("plain")
	// A file .git, as a linked worktree has, makes a root. A folder .git without HEAD does not.
	write(t, make("linked"), ".git", "gitdir: elsewhere\n")
	make("broken/.git")

	got, err := git.Repos(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var rel []string
	for _, dir := range got {
		r, _ := filepath.Rel(root, dir)
		rel = append(rel, filepath.ToSlash(r))
	}
	want := []string{".", "group/two", "linked", "one"}
	if !slices.Equal(rel, want) {
		t.Errorf("repos = %q, want %q", rel, want)
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := git.Repos(c, root); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: err = %v", err)
	}
}

func TestWeekly(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	at := func(days int) { t.Setenv("GIT_COMMITTER_DATE", now.AddDate(0, 0, -days).Format(time.RFC3339)) }
	at(100) // older than what is counted
	dir := newRepo(t)
	for i, days := range []int{20, 8, 1, 0} {
		at(days)
		write(t, dir, "a.txt", strings.Repeat("x\n", i+1))
		commit(t, dir, "change")
	}
	got, err := git.Weekly(ctx, dir, now, 12)
	want := []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 2}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Weekly = %v, %v, want %v", got, err, want)
	}
}
