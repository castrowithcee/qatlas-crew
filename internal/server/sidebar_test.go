package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func newTestRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	testutil.NoGitMaintenance(t)
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=Tester", "-c", "user.email=tester@example.invalid", "-c", "commit.gpgsign=false",
			"commit", "-q", "--allow-empty", "-m", "first"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestGitOfASpace(t *testing.T) {
	repo := newTestRepo(t)
	s := startServer(t, newFake())
	c, _ := s.attach(80, 24)
	plain := c.space(api.Launch{Dir: t.TempDir()})
	made := c.space(api.Launch{Dir: repo})
	c.waitEvent(state.EvSpaceGit, func(e api.Event) bool {
		if e.Space == plain.Space {
			t.Fatalf("a folder without a repository got %+v", e.Git)
		}
		return e.Space == made.Space && e.Git != nil && e.Git.Branch == "main"
	})
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	if len(st.Git) != 1 || st.Git[made.Space] != (api.Git{Branch: "main"}) {
		t.Errorf("git %+v", st.Git)
	}
	// On Windows a git that is reading right now keeps its files.
	testutil.WaitFor(t, deadline, "the repository to go", func() bool {
		return os.RemoveAll(filepath.Join(repo, ".git")) == nil
	})
	c.waitEvent(state.EvSpaceGit, func(e api.Event) bool { return e.Space == made.Space && e.Git == nil })
}

func TestProgramOfAPane(t *testing.T) {
	f := newFake()
	s := startServer(t, f)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := f.next(t)
	term.front(pty.Process{Name: "vim"})
	term.print(t, "x")
	c.waitEvent(state.EvPaneUpdated, func(e api.Event) bool {
		return e.Pane == made.Pane && e.Info != nil && e.Info.Program == "vim"
	})
}

func TestDirList(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"b", "A", filepath.Join("repo", ".git")} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"file", filepath.Join("repo", ".git", "HEAD")} {
		if err := os.WriteFile(filepath.Join(root, file), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"A", "b", "repo"}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(root, "b"), filepath.Join(root, "link")); err != nil {
			t.Fatal(err)
		}
		want = []string{"A", "b", "link", "repo"}
	}
	s := startServer(t, newFake())
	c := s.connect()
	var got api.Dirs
	c.must(api.MethodDirList, api.DirList{Path: root}, &got)
	var names []string
	for _, d := range got.Dirs {
		names = append(names, d.Name)
		if d.Repo != (d.Name == "repo") || d.Path != filepath.Join(root, d.Name) {
			t.Errorf("entry %+v", d)
		}
	}
	if !slices.Equal(names, want) || got.Path != root || got.Parent != filepath.Dir(root) || got.Repo || got.Truncated {
		t.Errorf("got %+v", got)
	}
	c.wantCode(api.CodeInvalid, api.MethodDirList, api.DirList{Path: "relative"})
	c.wantCode(api.CodeNotFound, api.MethodDirList, api.DirList{Path: filepath.Join(root, "none")})
}
