package git_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

// spyRepo is a repository in which every way to run a program of it leaves a file in the folder marks: hooks of the
// repository, a hooks path in its configuration, a file system monitor, a text filter, a text conversion and an
// external diff.
func spyRepo(t *testing.T) (dir, marks string) {
	t.Helper()
	dir = newRepo(t)
	marks = t.TempDir()
	tools := t.TempDir()
	spy := func(name string) string {
		return script(t, tools, name, `touch "`+filepath.ToSlash(marks)+`/`+name+`"; cat`)
	}
	for _, hook := range []string{"post-checkout", "post-index-change", "reference-transaction", "pre-commit", "post-commit", "post-merge"} {
		if err := os.WriteFile(filepath.Join(dir, ".git", "hooks", hook),
			[]byte("#!/bin/sh\ntouch \""+filepath.ToSlash(marks)+"/"+hook+"\"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(tools, "hooks")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	script(t, other, "pre-commit", `touch "`+filepath.ToSlash(marks)+`/hooks-path"`)
	write(t, dir, ".gitattributes", "*.txt filter=spy diff=spy\n")
	gitIn(t, dir, "config", "core.fsmonitor", spy("fsmonitor"))
	gitIn(t, dir, "config", "filter.spy.clean", spy("filter-clean"))
	gitIn(t, dir, "config", "filter.spy.smudge", spy("filter-smudge"))
	gitIn(t, dir, "config", "diff.spy.textconv", spy("textconv"))
	gitIn(t, dir, "config", "diff.external", spy("external"))
	write(t, dir, "a.txt", "two\n")
	commit(t, dir, "second")
	write(t, dir, "a.txt", "three\n")
	write(t, dir, "b.txt", "new\n")
	gitIn(t, dir, "add", "b.txt")
	write(t, dir, "c.txt", "untracked\n")
	return dir, marks
}

func marked(t *testing.T, marks string) []string {
	t.Helper()
	entries, err := os.ReadDir(marks)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func clear(t *testing.T, marks string) {
	t.Helper()
	for _, name := range marked(t, marks) {
		if err := os.Remove(filepath.Join(marks, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// readEverything calls every reading function on dir and its changes.
func readEverything(t *testing.T, dir string) {
	t.Helper()
	w, err := git.Status(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range w.Changes {
		for _, staged := range []bool{false, true} {
			if _, err := git.Compare(ctx, dir, c, staged); err != nil {
				t.Fatalf("Compare %q: %v", c.Path, err)
			}
		}
	}
	log, err := git.Log(ctx, dir, "", 0, 10)
	if err != nil || len(log) == 0 {
		t.Fatalf("log = %v, %v", log, err)
	}
	files, err := git.Touched(ctx, dir, log[0].ID, log[0].Parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if _, err := git.CompareCommit(ctx, dir, log[0].ID, log[0].Parent, f); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := git.Branches(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Head(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Repos(ctx, filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
}

// TestReadingRunsNoHook proves the spy repository can run a program, then that no reading call does.
func TestReadingRunsNoHook(t *testing.T) {
	dir, marks := spyRepo(t)

	gitIn(t, dir, "status")
	gitIn(t, dir, "add", "a.txt")
	gitIn(t, dir, "commit", "-q", "-m", "control")
	for _, name := range []string{"fsmonitor", "filter-clean", "pre-commit"} {
		if _, err := os.Stat(filepath.Join(marks, name)); err != nil {
			t.Fatalf("control: plain git did not run %s: %v", name, err)
		}
	}
	clear(t, marks)
	write(t, dir, "a.txt", "four\n")

	readEverything(t, dir)
	if got := marked(t, marks); len(got) != 0 {
		t.Errorf("reading ran %q", got)
	}
}

// TestReadingRunsNoHookOfHooksPath covers a hooks path in the configuration of the repository.
func TestReadingRunsNoHookOfHooksPath(t *testing.T) {
	dir, marks := spyRepo(t)
	hooks := t.TempDir()
	script(t, hooks, "pre-commit", `touch "`+filepath.ToSlash(marks)+`/hooks-path"`)
	gitIn(t, dir, "config", "core.hooksPath", filepath.ToSlash(hooks))
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "control")
	if _, err := os.Stat(filepath.Join(marks, "hooks-path")); err != nil {
		t.Fatalf("control: plain git did not run the hook: %v", err)
	}
	clear(t, marks)
	write(t, dir, "a.txt", "five\n")
	if _, err := git.Status(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Branches(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if got := marked(t, marks); len(got) != 0 {
		t.Errorf("reading ran %q", got)
	}
}
