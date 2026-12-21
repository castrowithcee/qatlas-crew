package git_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

// put writes a file and the folders above it.
func put(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, name, text)
}

func status(t *testing.T, root string) git.Work {
	t.Helper()
	w, err := git.Status(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func find(t *testing.T, root, name string) git.Change {
	t.Helper()
	w := status(t, root)
	i := slices.IndexFunc(w.Changes, func(c git.Change) bool { return c.Path == name })
	if i < 0 {
		t.Fatalf("%q is no change: %+v", name, w.Changes)
	}
	return w.Changes[i]
}

// oddNames are names git would quote or take for something else. Windows lacks most of them.
func oddNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"-dash", "sub dir/ü", "[glob]"}
	}
	return []string{"new one\n\"ü", "-dash", "*.go", ":(top)x", "a\\b", "sub dir/ü", "[glob]"}
}

// work fills a repository with every kind of change.
func work(t *testing.T) string {
	t.Helper()
	root := newRepo(t)
	for name, text := range map[string]string{"both": "1\n", "changed": "1\n", "gone": "1\n", "typed": "1\n", "x.go": "1\n",
		"moved": "a long enough text\nto be found again\n", "bin": "\x00\x01", "unstaged gone": "1\n"} {
		put(t, root, name, text)
	}
	commit(t, root, "first")
	put(t, root, "both", "2\n")
	put(t, root, "bin", "\x00\x02")
	gitIn(t, root, "add", "both", "bin")
	gitIn(t, root, "mv", "moved", "to")
	gitIn(t, root, "rm", "-q", "gone")
	put(t, root, "both", "3\n")
	put(t, root, "changed", "2\n")
	put(t, root, "x.go", "2\n")
	for _, name := range []string{"unstaged gone", "typed"} {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("both", filepath.Join(root, "typed")); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range oddNames() {
		put(t, root, name, "1\n")
	}
	return root
}

// TestStagingAgreesWithGit stages and unstages each change alone in one repository and with git in a copy of it.
func TestStagingAgreesWithGit(t *testing.T) {
	root := work(t)
	twin := filepath.Join(t.TempDir(), "twin")
	index := func(dir string) string { return gitIn(t, dir, "ls-files", "--stage", "-z") }
	same := func(about string) {
		t.Helper()
		if a, b := index(root), index(twin); a != b {
			t.Errorf("%s: the index is %q, with git %q", about, a, b)
		}
	}
	if err := os.CopyFS(twin, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		// A link is not copied as one by every version.
		_ = os.Remove(filepath.Join(twin, "typed"))
		if err := os.Symlink("both", filepath.Join(twin, "typed")); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range status(t, root).Changes {
		if !c.Open() {
			continue
		}
		if err := git.Stage(t.Context(), root, []git.Change{c}); err != nil {
			t.Fatal(err)
		}
		gitIn(t, twin, "--literal-pathspecs", "add", "-A", "--", c.Path)
		same("after staging " + c.Path)
	}
	if w := status(t, root); slices.ContainsFunc(w.Changes, git.Change.Open) {
		t.Errorf("something is left: %+v", w.Changes)
	}
	for _, c := range status(t, root).Changes {
		if err := git.Unstage(t.Context(), root, []git.Change{c}); err != nil {
			t.Fatal(err)
		}
		paths := []string{c.Path}
		if c.From != "" {
			paths = append(paths, c.From)
		}
		gitIn(t, twin, append([]string{"--literal-pathspecs", "reset", "-q", "--"}, paths...)...)
		same("after unstaging " + c.Path)
	}
	if w := status(t, root); slices.ContainsFunc(w.Changes, git.Change.Staged) {
		t.Errorf("something is staged: %+v", w.Changes)
	}
}

func TestStageManyPaths(t *testing.T) {
	root := newRepo(t)
	for i := range 300 {
		put(t, root, strings.Repeat("n", 100)+"/"+strings.Repeat("x", i%10)+string(rune('a'+i%26))+strings.Repeat("y", i/26), "1")
	}
	changes := status(t, root).Changes
	if len(changes) < 200 {
		t.Fatalf("only %d changes", len(changes))
	}
	if err := git.Stage(t.Context(), root, changes); err != nil {
		t.Fatal(err)
	}
	if err := git.Unstage(t.Context(), root, changes); err != nil {
		t.Fatal(err)
	}
	if now := status(t, root).Changes; !slices.Equal(now, changes) {
		t.Errorf("%d changes are left", len(now))
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestDiscard(t *testing.T) {
	root := work(t)
	bin := t.TempDir()
	var trashed []string
	trash := func(_ context.Context, name string) error {
		trashed = append(trashed, filepath.Base(name))
		return os.Rename(name, filepath.Join(bin, filepath.Base(name)))
	}
	names, want := []string{"both", "typed", "unstaged gone", "[glob]"}, []string{"both", "typed", "[glob]"}
	if runtime.GOOS != "windows" {
		names, want = append(names, "*.go"), append(want, "*.go")
	} else {
		want = []string{"both", "[glob]"} // no link was made there, so "typed" is a deletion
	}
	for _, name := range names {
		if err := git.Discard(t.Context(), root, find(t, root, name), trash); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if !slices.Equal(trashed, want) || readFile(t, filepath.Join(bin, "both")) != "3\n" {
		t.Errorf("the trash holds %q, want %q", trashed, want)
	}
	// What is staged stays, and only that file is put back.
	if readFile(t, filepath.Join(root, "both")) != "2\n" || readFile(t, filepath.Join(root, "unstaged gone")) != "1\n" || readFile(t, filepath.Join(root, "x.go")) != "2\n" {
		t.Error("the working tree is wrong")
	}
	if c := find(t, root, "both"); c.Index != git.Modified || c.Open() {
		t.Errorf("got %+v", c)
	}
	full := errors.New("full")
	if err := git.Discard(t.Context(), root, find(t, root, "changed"), func(context.Context, string) error { return full }); !errors.Is(err, full) {
		t.Errorf("got %v", err)
	}
	if readFile(t, filepath.Join(root, "changed")) != "2\n" {
		t.Error("a change is gone that the trash did not take")
	}
}

// TestDiscardDeletesNothingInTheWay discards where git would make way for the file.
func TestDiscardDeletesNothingInTheWay(t *testing.T) {
	root := newRepo(t)
	put(t, root, "dir/file", "1")
	put(t, root, "file", "1")
	commit(t, root, "second")
	for _, name := range []string{"dir", "file"} {
		if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, root, "dir", "mine")
	put(t, root, "file/mine", "mine")
	for _, name := range []string{"dir/file", "file"} {
		if err := git.Discard(t.Context(), root, find(t, root, name), nil); !errors.Is(err, git.ErrBlocked) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	for _, name := range []string{"dir", "file/mine"} {
		if got := readFile(t, filepath.Join(root, name)); got != "mine" {
			t.Errorf("%s: %q", name, got)
		}
	}
	if err := git.Discard(t.Context(), root, git.Change{Path: "x", Unmerged: true}, nil); !errors.Is(err, git.ErrKeeps) {
		t.Errorf("a conflict gives %v", err)
	}
}

func TestCommit(t *testing.T) {
	root := newRepo(t)
	marks := t.TempDir()
	commitWith := func(message string) (string, error) {
		var said bytes.Buffer
		_, err := git.Commit(t.Context(), root, message, &said)
		return said.String(), err
	}
	hook := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, ".git", "hooks", name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	hook("post-index-change", `touch "`+filepath.ToSlash(marks)+`/index"`)
	put(t, root, "a", "1")
	if err := git.Stage(t.Context(), root, status(t, root).Changes); err != nil {
		t.Fatal(err)
	}
	if got := marked(t, marks); len(got) != 0 {
		t.Errorf("staging ran %q", got)
	}
	hook("pre-commit", "echo checked; git diff --cached --name-only")
	said, err := commitWith("one\n\n# not a comment\nbody")
	if err != nil || !strings.Contains(said, "checked") {
		t.Errorf("got %q, %v", said, err)
	}
	if text := gitIn(t, root, "log", "-1", "--format=%B"); text != "one\n\n# not a comment\nbody\n\n" {
		t.Errorf("the message is %q", text)
	}
	hook("pre-commit", "echo 'no such luck'; exit 1")
	put(t, root, "a", "2")
	gitIn(t, root, "add", "a")
	if said, err := commitWith("two"); err == nil || !strings.Contains(said, "no such luck") || !strings.Contains(err.Error(), "no such luck") {
		t.Errorf("got %q, %v", said, err)
	}
	if !find(t, root, "a").Staged() {
		t.Error("the refused commit took the change")
	}
	gitIn(t, root, "config", "--unset", "user.email")
	gitIn(t, root, "config", "user.useConfigOnly", "true")
	hook("pre-commit", "exit 0")
	if _, err := git.Commit(t.Context(), root, "three", nil); err == nil || !strings.Contains(err.Error(), "user.email") {
		t.Errorf("without an identity: %v", err)
	}
}

// TestNamesOfChanges stages, commits and discards the files with the odd names, which no reading call is asked for.
func TestNamesOfChanges(t *testing.T) {
	root := newRepo(t)
	for _, name := range oddNames() {
		put(t, root, name, "1\n")
	}
	if err := git.Stage(t.Context(), root, status(t, root).Changes); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Commit(t.Context(), root, "odd", nil); err != nil {
		t.Fatal(err)
	}
	if w := status(t, root); len(w.Changes) != 0 {
		t.Errorf("left: %+v", w.Changes)
	}
}

// putAll writes the files of a map.
func putAll(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		put(t, dir, name, text)
	}
}
