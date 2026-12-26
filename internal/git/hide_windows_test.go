package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/git"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The fake git notes each run that has a window.
func init() {
	dir := os.Getenv(fakeDir)
	if dir == "" || !testutil.HasConsoleWindow() {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "windows"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		panic(err)
	}
	_, _ = f.WriteString(strings.Join(os.Args[1:], " ") + "\n")
	_ = f.Close()
}

func TestGitOpensNoWindow(t *testing.T) {
	if !testutil.WithoutConsole(t) {
		return
	}
	dir := fakeGit(t, "", "abc\n", tree, "", "")
	windows := func() string {
		data, err := os.ReadFile(filepath.Join(dir, "windows"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(data)
	}
	if _, err := git.HeadCommit(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Files(t.Context(), dir, "HEAD"); err != nil {
		t.Fatal(err)
	}
	if err := git.Stage(t.Context(), dir, []git.Change{{Path: "a.txt", Tree: git.Modified}}); err != nil {
		t.Fatal(err)
	}
	if runs := readRuns(dir); len(runs) != 3 {
		t.Fatalf("git ran as %q, want 3 runs", runs)
	}
	if got := windows(); got != "" {
		t.Fatalf("a window opened for\n%s", got)
	}
	// The same git started in the plain way shows that a window would have been noticed.
	if out, err := exec.Command("git", "plain").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := windows(); got != "plain\n" {
		t.Fatalf("noticed windows for %q, want one for the plain start", got)
	}
}
