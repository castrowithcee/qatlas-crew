package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeText(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// copies fills a folder with n copies of the repository repo. It first removes
// what git can do without, because many small files take long on Windows.
func copies(t *testing.T, repo string, n int) string {
	t.Helper()
	for _, name := range []string{"hooks", "info", "logs", "description", "COMMIT_EDITMSG"} {
		if err := os.RemoveAll(filepath.Join(repo, ".git", name)); err != nil {
			t.Fatal(err)
		}
	}
	folder := t.TempDir()
	for i := range n {
		dir := filepath.Join(folder, fmt.Sprintf("r%03d", i))
		if err := os.CopyFS(dir, os.DirFS(repo)); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

func TestGitOfTheFocusedPane(t *testing.T) {
	repo := newTestRepo(t)
	folder := copies(t, repo, 2)
	writeText(t, filepath.Join(folder, "r000", "new.txt"), "a\n")
	s := startServer(t, newFake())
	c, _ := s.attach(80, 24)
	other, _ := s.attach(80, 24)
	made := c.space(api.Launch{Dir: repo})
	sums := other.space(api.Launch{Dir: folder})

	c.waitEvent(api.EventPaneGit, func(e api.Event) bool {
		return e.PaneGit.Pane == made.Pane && e.PaneGit.Dir != "" && e.PaneGit.Git != nil &&
			*e.PaneGit.Git == (api.Git{Branch: "main"})
	})
	want := api.GitFolder{Repos: 2, Files: 1, Dirty: 1, NoUpstream: 2}
	other.waitEvent(api.EventPaneGit, func(e api.Event) bool {
		return e.PaneGit.Pane == sums.Pane && e.PaneGit.Git == nil && e.PaneGit.Folder != nil && *e.PaneGit.Folder == want
	})
	c.waitEvent(state.EvSpaceGit, func(e api.Event) bool {
		return e.Space == sums.Space && e.Git == nil && e.Folder != nil && *e.Folder == want
	})

	writeText(t, filepath.Join(repo, "new.txt"), "a\nb\n")
	changed := api.Git{Branch: "main", Files: 1, Added: 2}
	c.waitEvent(state.EvSpaceGit, func(e api.Event) bool { return e.Space == made.Space && e.Git != nil && *e.Git == changed })
	c.waitEvent(api.EventPaneGit, func(e api.Event) bool { return e.PaneGit.Git != nil && *e.PaneGit.Git == changed })
	wantState(c, made, sums, changed, want)
}

func wantState(c *testClient, made, sums api.Created, repo api.Git, folder api.GitFolder) {
	c.t.Helper()
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	if st.Git[made.Space] != repo || st.Folders[sums.Space] != folder || st.PaneGit == nil || st.PaneGit.Pane != made.Pane {
		c.t.Errorf("git %+v, folders %+v, pane %+v", st.Git, st.Folders, st.PaneGit)
	}
}

func TestGitFollowsTheDirectoryOfAPane(t *testing.T) {
	repo := newTestRepo(t)
	plain := t.TempDir()
	f := newFake()
	s := startServer(t, f)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Dir: plain})
	term := f.next(t)
	c.waitEvent(api.EventPaneGit, func(e api.Event) bool {
		return e.PaneGit.Pane == made.Pane && e.PaneGit.Git == nil && e.PaneGit.Folder == nil
	})
	term.setDir(repo)
	c.waitEvent(api.EventPaneGit, func(e api.Event) bool {
		return e.PaneGit.Git != nil && e.PaneGit.Git.Branch == "main"
	})
}

// atOnce returns the most git processes that ran at the same time, from the
// trace git wrote of each.
func atOnce(t *testing.T, trace string) (most, total int) {
	t.Helper()
	f, err := os.Open(trace)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type mark struct {
		at    string
		delta int
	}
	var marks []mark
	started := map[string]bool{}
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var e struct{ Event, Sid, Time string }
		if json.Unmarshal(lines.Bytes(), &e) != nil || strings.Contains(e.Sid, "/") {
			continue // a line still being written, or what git started itself
		}
		switch e.Event {
		case "version":
			started[e.Sid] = true
			marks = append(marks, mark{e.Time, 1})
		case "atexit":
			marks = append(marks, mark{e.Time, -1})
		}
	}
	slices.SortStableFunc(marks, func(a, b mark) int { return strings.Compare(a.at, b.at) })
	running := 0
	for _, m := range marks {
		running += m.delta
		most = max(most, running)
	}
	return most, len(started)
}

func TestGitOfManyRepositoriesRunsFewProcesses(t *testing.T) {
	repo := newTestRepo(t)
	folder := copies(t, repo, 100)
	var single []string
	for range 6 {
		dir := filepath.Join(copies(t, repo, 1), "r000")
		writeText(t, filepath.Join(dir, "new.txt"), "a\n")
		single = append(single, dir)
	}
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE2_EVENT", trace)
	s := startServer(t, newFake())

	// Without a client nothing runs.
	plain := s.connect()
	for _, dir := range append([]string{folder}, single...) {
		plain.must(api.MethodSpaceCreate, api.SpaceCreate{Launch: api.Launch{Dir: dir}}, nil)
	}
	if s.watched() {
		t.Fatal("watched without an attached client")
	}
	if _, err := os.Stat(trace); err == nil {
		t.Fatal("git ran without a client")
	}

	c, _ := s.attach(80, 24)
	c.waitEvent(state.EvSpaceGit, func(e api.Event) bool { return e.Folder != nil && e.Folder.Repos == 100 })
	testutil.WaitFor(t, deadline, "the single repositories", func() bool {
		var st api.State
		c.must(api.MethodStateGet, nil, &st)
		return len(st.Git) == len(single)
	})
	s.stop()
	most, total := atOnce(t, trace)
	if most > gitParallel || total < 100 {
		t.Errorf("%d git processes at once, %d in all", most, total)
	}
}
