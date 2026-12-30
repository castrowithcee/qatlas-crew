package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// treeSpace is gitSpace with a folder for new worktrees.
func treeSpace(t *testing.T) (c *testClient, at api.GitAt, dir, trees string) {
	t.Helper()
	c, at, dir = gitSpace(t)
	return c, at, dir, t.TempDir()
}

func addTree(t *testing.T, c *testClient, at api.GitAt, branch string, create bool, path string) (out api.WorktreeOpened) {
	t.Helper()
	c.must(api.MethodGitWorktreeCreate, api.WorktreeCreate{GitAt: at, Branch: branch, New: create, Path: path, Focus: true}, &out)
	if out.Status != api.ActionDone || out.Group == "" || out.Pane == "" {
		t.Fatalf("create: %+v", out)
	}
	return out
}

func checkTree(t *testing.T, c *testClient, at api.GitAt, path string) (out api.WorktreeCheck) {
	t.Helper()
	c.must(api.MethodGitWorktreeCheck, api.WorktreeAt{GitAt: at, Path: path}, &out)
	return out
}

func removeTree(t *testing.T, c *testClient, at api.GitAt, path, revision string, confirm bool) (out api.WorktreeRemoved) {
	t.Helper()
	c.must(api.MethodGitWorktreeRemove, api.WorktreeRemove{GitAt: at, Path: path, Revision: revision, Confirm: confirm}, &out)
	return out
}

func listTrees(t *testing.T, c *testClient, at api.GitAt) []api.GitWorktree {
	t.Helper()
	var out api.GitWorktrees
	c.must(api.MethodGitWorktrees, at, &out)
	return out.Worktrees
}

func groups(c *testClient) (all []*state.Group) {
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	for _, sp := range st.Spaces {
		all = append(all, sp.Groups...)
	}
	return all
}

func branchExists(dir, branch string) bool {
	cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	cmd.Dir = dir
	return cmd.Run() == nil
}

func TestWorktreeCreateAndOpen(t *testing.T) {
	c, at, dir, trees := treeSpace(t)
	fresh := filepath.Join(trees, "new")
	made := addTree(t, c, at, "topic", true, fresh)
	if list := listTrees(t, c, at); len(list) != 2 || !list[0].Main || list[1].Group != made.Group || list[1].Branch != "topic" {
		t.Errorf("list: %+v", list)
	}

	// The group stands for its folder, and new tabs and panes start there.
	var status api.GitStatus
	c.must(api.MethodGitStatus, api.GitStatusRead{GitAt: api.GitAt{Space: made.Group}}, &status)
	if status.Branch != "topic" {
		t.Errorf("status of the group: %+v", status)
	}
	var tab, split api.Created
	c.must(api.MethodTabCreate, api.TabCreate{Space: made.Space, Group: made.Group}, &tab)
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: tab.Pane, Direction: api.Right}, &split)
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	for _, p := range st.Panes {
		if p.ID != tab.Pane && p.ID != split.Pane {
			continue
		}
		if !githost.SamePath(p.Dir, fresh) {
			t.Errorf("pane %s starts in %q", p.ID, p.Dir)
		}
	}

	var again api.WorktreeOpened
	c.must(api.MethodGitWorktreeOpen, api.WorktreeOpen{GitAt: at, Path: fresh, Focus: true}, &again)
	if again.Group != made.Group || len(groups(c)) != 1 {
		t.Errorf("opened twice: %+v, %d groups", again, len(groups(c)))
	}

	gitAt(t, filepath.Join(dir, "a"), "branch", "old")
	other := addTree(t, c, at, "old", false, filepath.Join(trees, "old"))
	c.must(api.MethodGroupClose, api.Target{ID: other.Group}, nil)
	if _, err := os.Stat(other.Path); err != nil || len(groups(c)) != 1 {
		t.Errorf("closing a group: %v, %d groups", err, len(groups(c)))
	}

	// Nothing that exists is written over, and only what git lists is opened or removed.
	c.wantCode(api.CodeInvalid, api.MethodGitWorktreeCreate, api.WorktreeCreate{GitAt: at, Branch: "x", New: true, Path: trees})
	c.wantCode(api.CodeNotFound, api.MethodGitWorktreeOpen, api.WorktreeOpen{GitAt: at, Path: trees})
	c.wantCode(api.CodeNotFound, api.MethodGitWorktreeCheck, api.WorktreeAt{GitAt: at, Path: trees})
	c.wantCode(api.CodeInvalid, api.MethodGitWorktreeCheck, api.WorktreeAt{GitAt: at, Path: filepath.Join(dir, "a")})
}

func TestWorktreeRemove(t *testing.T) {
	c, at, dir, trees := treeSpace(t)
	repo := filepath.Join(dir, "a")
	clean := addTree(t, c, at, "clean", true, filepath.Join(trees, "clean"))
	now := checkTree(t, c, at, clean.Path)
	if now.NeedsConfirm {
		t.Fatalf("check: %+v", now)
	}
	if out := removeTree(t, c, at, clean.Path, now.Revision, false); out.Status != api.ActionDone {
		t.Fatalf("remove: %+v", out)
	}
	if _, err := os.Stat(clean.Path); err == nil || len(groups(c)) != 0 || !branchExists(repo, "clean") {
		t.Errorf("folder %v, groups %d, branch %v", err, len(groups(c)), branchExists(repo, "clean"))
	}

	dirty := addTree(t, c, at, "dirty", true, filepath.Join(trees, "dirty"))
	put(t, filepath.Join(dirty.Path, "new"), "1\n")
	now = checkTree(t, c, at, dirty.Path)
	if !now.NeedsConfirm || now.Added != 1 || !slices.Equal(now.Files, []string{"new"}) {
		t.Fatalf("check: %+v", now)
	}
	c.wantCode(api.CodeInvalid, api.MethodGitWorktreeRemove,
		api.WorktreeRemove{GitAt: at, Path: dirty.Path, Revision: now.Revision})
	put(t, filepath.Join(dirty.Path, "kept"), "changed\n")
	out := removeTree(t, c, at, dirty.Path, now.Revision, true)
	if out.Status != api.ActionFailed || out.Check == nil || out.Check.Modified != 1 {
		t.Fatalf("stale: %+v", out)
	}
	if out = removeTree(t, c, at, dirty.Path, out.Check.Revision, true); out.Status != api.ActionDone {
		t.Fatalf("confirmed: %+v", out)
	}
	if _, err := os.Stat(dirty.Path); err == nil || !branchExists(repo, "dirty") {
		t.Errorf("folder %v, branch %v", err, branchExists(repo, "dirty"))
	}

	locked := addTree(t, c, at, "locked", true, filepath.Join(trees, "locked"))
	gitAt(t, repo, "worktree", "lock", locked.Path)
	c.wantCode(api.CodeInvalid, api.MethodGitWorktreeRemove, api.WorktreeRemove{GitAt: at, Path: locked.Path, Confirm: true})
}

func TestWorktreeRemoveWithAgent(t *testing.T) {
	dir, trees := t.TempDir(), t.TempDir()
	repo := filepath.Join(dir, "a")
	gitAt(t, repo, "init", "-q", "-b", "main")
	put(t, filepath.Join(repo, "kept"), "one\n")
	commitAll(t, repo, "first")
	fake := newFake()
	c, _ := startServer(t, fake).attach(80, 24)
	at := api.GitAt{Space: c.space(api.Launch{Dir: dir}).Space, Repo: "a"}
	fake.next(t)
	made := addTree(t, c, at, "topic", true, filepath.Join(trees, "topic"))
	term := fake.next(t)
	term.front(pty.Process{Name: "claude", Args: []string{"claude"}})
	term.print(t, "ready")
	c.waitEvent(state.EvPaneUpdated, func(e api.Event) bool { return e.Pane == made.Pane })
	testutil.WaitFor(t, deadline, "the agent", func() bool { return len(checkTree(t, c, at, made.Path).Agents) == 1 })
	now := checkTree(t, c, at, made.Path)
	if !now.NeedsConfirm || !strings.Contains(now.Agents[0].Name, "claude") || !now.Agents[0].Group {
		t.Fatalf("check: %+v", now)
	}
	c.wantCode(api.CodeInvalid, api.MethodGitWorktreeRemove,
		api.WorktreeRemove{GitAt: at, Path: made.Path, Revision: now.Revision})
	if out := removeTree(t, c, at, made.Path, now.Revision, true); out.Status != api.ActionDone {
		t.Fatalf("remove: %+v", out)
	}
	term.mu.Lock()
	defer term.mu.Unlock()
	if !term.killed {
		t.Error("the program still runs")
	}
}

func TestWorktreeGroupSurvivesRestart(t *testing.T) {
	dir, trees, data := t.TempDir(), t.TempDir(), t.TempDir()
	repo := filepath.Join(dir, "a")
	gitAt(t, repo, "init", "-q", "-b", "main")
	put(t, filepath.Join(repo, "kept"), "one\n")
	commitAll(t, repo, "first")
	s := startSaved(t, newFake(), data, 0)
	c, _ := s.attach(80, 24)
	at := api.GitAt{Space: c.space(api.Launch{Dir: repo}).Space}
	made := addTree(t, c, at, "topic", true, filepath.Join(trees, "topic"))
	s.stop()
	c, _ = startSaved(t, newFake(), data, 0).attach(80, 24)
	if all := groups(c); len(all) != 1 || all[0].ID != made.Group || !githost.SamePath(all[0].Path, made.Path) {
		t.Fatalf("groups: %+v", all)
	}
	var status api.GitStatus
	c.must(api.MethodGitStatus, api.GitStatusRead{GitAt: api.GitAt{Space: made.Group}}, &status)
	if status.Branch != "topic" {
		t.Errorf("status: %+v", status)
	}
}

func TestWorktreeSuggestion(t *testing.T) {
	trees := t.TempDir()
	t.Setenv("HOME", trees)
	t.Setenv("USERPROFILE", trees)
	c, at, _ := gitSpace(t)
	var got api.WorktreeSuggestion
	c.must(api.MethodGitWorktreeSuggest, api.WorktreeSuggest{GitAt: at, Branch: "Feature/One"}, &got)
	if want := filepath.Join(trees, ".qatlas", "crew", "worktrees", "a", "feature-one"); got.Path != want {
		t.Errorf("path %q, want %q", got.Path, want)
	}
	c.must(api.MethodGitWorktreeSuggest, api.WorktreeSuggest{GitAt: at}, &got)
	if !strings.HasPrefix(got.Branch, "worktree/") {
		t.Errorf("branch %q", got.Branch)
	}
}

func TestWorktreeSplitStartsBesidePane(t *testing.T) {
	c, at, dir, trees := treeSpace(t)
	made := addTree(t, c, at, "topic", true, filepath.Join(trees, "topic"))
	sub := filepath.Join(made.Path, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	for start, want := range map[string]string{sub: sub, dir: made.Path} {
		var tab, split api.Created
		c.must(api.MethodTabCreate, api.TabCreate{Space: made.Space, Group: made.Group, Launch: api.Launch{Dir: start}}, &tab)
		c.must(api.MethodPaneSplit, api.PaneSplit{Pane: tab.Pane, Direction: api.Right}, &split)
		var st api.State
		c.must(api.MethodStateGet, nil, &st)
		for _, p := range st.Panes {
			if p.ID == split.Pane && !githost.SamePath(p.Dir, want) {
				t.Errorf("split of a pane in %q starts in %q, want %q", start, p.Dir, want)
			}
		}
	}
}

func TestWorktreeRemoveFailureKeepsGroup(t *testing.T) {
	dir, trees := t.TempDir(), t.TempDir()
	repo := filepath.Join(dir, "a")
	gitAt(t, repo, "init", "-q", "-b", "main")
	put(t, filepath.Join(repo, "kept"), "one\n")
	commitAll(t, repo, "first")
	fake := newFake()
	c, _ := startServer(t, fake).attach(80, 24)
	at := api.GitAt{Space: c.space(api.Launch{Dir: dir}).Space, Repo: "a"}
	fake.next(t)
	made := addTree(t, c, at, "topic", true, filepath.Join(trees, "topic"))
	term := fake.next(t)
	now := checkTree(t, c, at, made.Path)
	// git refuses to remove a worktree with submodules without force, which nothing here would give.
	put(t, filepath.Join(repo, ".git", "worktrees", "topic", "modules", "x"), "x\n")
	out := removeTree(t, c, at, made.Path, now.Revision, true)
	if out.Status != api.ActionFailed || len(out.Output) == 0 || out.Hint == "" {
		t.Fatalf("remove: %+v", out)
	}
	fake.next(t) // the program of the group runs again
	term.mu.Lock()
	killed := term.killed
	term.mu.Unlock()
	if !killed || len(groups(c)) != 1 {
		t.Errorf("killed %v, groups %d", killed, len(groups(c)))
	}
	if _, err := os.Stat(made.Path); err != nil || !branchExists(repo, "topic") {
		t.Errorf("folder %v, branch %v", err, branchExists(repo, "topic"))
	}
}

func TestWorktreeInsideAnotherIsKept(t *testing.T) {
	c, at, dir, trees := treeSpace(t)
	outer := addTree(t, c, at, "outer", true, filepath.Join(trees, "outer"))
	inner := filepath.Join(outer.Path, "inner")
	gitAt(t, filepath.Join(dir, "a"), "worktree", "add", "-q", "-b", "inner", inner)
	c.wantCode(api.CodeInvalid, api.MethodGitWorktreeCheck, api.WorktreeAt{GitAt: at, Path: outer.Path})
	c.wantCode(api.CodeInvalid, api.MethodGitWorktreeRemove,
		api.WorktreeRemove{GitAt: at, Path: outer.Path, Confirm: true})
	if _, err := os.Stat(inner); err != nil {
		t.Error(err)
	}
}
