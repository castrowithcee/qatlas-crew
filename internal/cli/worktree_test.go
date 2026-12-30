// The cases of these tests follow those of herdr (tests/cli/workspace.rs), Copyright herdr contributors, licensed under
// the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// startRepo starts a session without a space and makes a repository with one commit in base.
func startRepo(t *testing.T) (base, repo string, tr *tracker) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	l := newHome(t)
	t.Setenv(envSession, "")
	t.Setenv(envPane, "")
	base = shortDir(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "xdg"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(base, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo = filepath.Join(base, "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "config", "user.name", "Tester")
	runGit(t, repo, "config", "user.email", "tester@example.invalid")
	writeFile(t, filepath.Join(repo, "README.md"), "one\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "first")
	tr = track(t)
	startSession(t, l, "default")
	t.Cleanup(func() {
		qcrew(t, 0, "stop")
		tr.waitLive(t, 0)
	})
	return base, repo, tr
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ctlJSON[T any](t *testing.T, args ...string) (out T) {
	t.Helper()
	text, _ := ctl(t, "", 0, append(args, "--output", "json")...)
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%v: %s", err, text)
	}
	return out
}

type treeRow struct{ Branch, Path, Space, Group string }

func treeListed(t *testing.T, branch string, args ...string) (found treeRow) {
	t.Helper()
	for _, row := range ctlJSON[[]treeRow](t, append([]string{"worktree", "list"}, args...)...) {
		if row.Branch == branch {
			return row
		}
	}
	t.Fatalf("no worktree has %s", branch)
	return found
}

// removeClean removes a worktree without --force, once its shell waits at the prompt.
func removeClean(t *testing.T, group string) {
	t.Helper()
	var last string
	testutil.WaitFor(t, deadline, "the removal of "+group, func() bool {
		var out, errb strings.Builder
		code := RunControl([]string{"worktree", "remove", "--space", group}, strings.NewReader(""), &out, &errb)
		last = errb.String()
		return code == 0
	})
	if t.Failed() {
		t.Log(last)
	}
}

func TestWorktreeManagement(t *testing.T) {
	base, repo, _ := startRepo(t)
	checkout := filepath.Join(base, "checkout")
	const branch = "worktree/cli-wrapper"
	made := ctlJSON[api.WorktreeOpened](t, "worktree", "create", "--cwd", repo, "--branch", branch, "--path", checkout,
		"--label", "review")
	if made.Status != api.ActionDone || made.Branch != branch || made.Group == "" {
		t.Fatalf("create: %+v", made)
	}
	if _, err := os.Stat(filepath.Join(checkout, "README.md")); err != nil {
		t.Fatal(err)
	}
	// The repository had no space, so it got one.
	parent := string(made.Space)
	if row := treeListed(t, branch, "--space", parent); row.Group != string(made.Group) {
		t.Errorf("list: %+v", row)
	}
	again := ctlJSON[api.WorktreeOpened](t, "worktree", "open", "--space", parent, "--branch", branch)
	if !again.AlreadyOpen || again.Group != made.Group {
		t.Errorf("open again: %+v", again)
	}
	table, _ := ctl(t, "", 0, "worktree", "list", "--space", parent)
	if !strings.Contains(table, branch) || !strings.Contains(table, string(made.Group)) {
		t.Errorf("table: %q", table)
	}

	writeFile(t, filepath.Join(checkout, "README.md"), "dirty\n")
	_, msg := ctl(t, "", 1, "worktree", "remove", "--space", string(made.Group))
	if !strings.Contains(msg, "README.md") || !strings.Contains(msg, "--force") {
		t.Errorf("remove: %s", msg)
	}
	if _, err := os.Stat(checkout); err != nil {
		t.Fatal(err)
	}
	removed := ctlJSON[api.WorktreeRemoved](t, "worktree", "remove", "--space", string(made.Group), "--force")
	if _, err := os.Stat(checkout); removed.Status != api.ActionDone || !os.IsNotExist(err) {
		t.Errorf("forced: %+v, %v", removed, err)
	}
	runGit(t, repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
}

func TestWorktreeOpenByPathAndBranch(t *testing.T) {
	base, repo, _ := startRepo(t)
	checkout := filepath.Join(base, "external-checkout")
	const branch = "worktree/cli-open-existing"
	runGit(t, repo, "worktree", "add", "--quiet", "-b", branch, checkout, "HEAD")
	t.Chdir(base)

	opened := ctlJSON[api.WorktreeOpened](t, "worktree", "open", "--cwd", "repo", "--path", "external-checkout")
	if opened.AlreadyOpen || opened.Branch != branch || opened.Group == "" {
		t.Fatalf("open: %+v", opened)
	}
	if row := treeListed(t, branch, "--cwd", "repo"); row.Group != string(opened.Group) {
		t.Errorf("list: %+v", row)
	}
	again := ctlJSON[api.WorktreeOpened](t, "worktree", "open", "--space", string(opened.Space), "--branch", branch)
	if !again.AlreadyOpen || again.Group != opened.Group {
		t.Errorf("open again: %+v", again)
	}
	main := ctlJSON[api.WorktreeOpened](t, "worktree", "open", "--cwd", "repo", "--branch", "main")
	if !main.AlreadyOpen || main.Space != opened.Space || main.Group != "" {
		t.Errorf("open main: %+v", main)
	}
	removeClean(t, string(opened.Group))
	if _, err := os.Stat(checkout); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
}

func TestWorktreeCreateBaseAndExistingBranch(t *testing.T) {
	base, repo, _ := startRepo(t)
	runGit(t, repo, "branch", "old")
	writeFile(t, filepath.Join(repo, "later"), "two\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "second")

	from := ctlJSON[api.WorktreeOpened](t, "worktree", "create", "--cwd", repo, "--branch", "from-old", "--base", "old")
	if _, err := os.Stat(filepath.Join(from.Path, "later")); from.Status != api.ActionDone || !os.IsNotExist(err) {
		t.Errorf("base: %+v, %v", from, err)
	}
	old := ctlJSON[api.WorktreeOpened](t, "worktree", "create", "--cwd", repo, "--branch", "old")
	if old.Status != api.ActionDone || old.Branch != "old" {
		t.Errorf("existing branch: %+v", old)
	}
	named := ctlJSON[api.WorktreeOpened](t, "worktree", "create", "--cwd", repo)
	if !strings.HasPrefix(named.Branch, "worktree/") {
		t.Errorf("suggested branch: %+v", named)
	}

	// A failed answer is a failed command, and nothing passes as an option of git.
	evil := filepath.Join(base, "evil")
	for _, args := range [][]string{
		{"--branch", "x", "--base", "--detach"},
		{"--branch", "--detach"},
		{"--branch", "y", "--base", "no-such-ref"},
	} {
		ctl(t, "", 1, append([]string{"worktree", "create", "--cwd", repo, "--path", evil}, args...)...)
		if _, err := os.Stat(evil); !os.IsNotExist(err) {
			t.Errorf("%v made the folder: %v", args, err)
		}
	}
}

func TestWorktreeRemoveNamesPrograms(t *testing.T) {
	base, repo, tr := startRepo(t)
	checkout := filepath.Join(base, "checkout-with-process")
	made := ctlJSON[api.WorktreeOpened](t, "worktree", "create", "--cwd", repo, "--branch", "busy", "--path", checkout)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// A tab of the group, started in its folder, runs a program.
	t.Setenv(envSession, "default")
	ctl(t, "", 0, "pane", "split", string(made.Pane), "--direction", "right", "--", exe, "test-answer", tr.addr)
	tr.waitLive(t, 1)

	_, msg := ctl(t, "", 1, "worktree", "remove", "--space", string(made.Group))
	if !strings.Contains(msg, "program ") {
		t.Errorf("remove: %s", msg)
	}
	ctl(t, "", 0, "worktree", "remove", "--space", string(made.Group), "--force")
	tr.waitLive(t, 0)
	if _, err := os.Stat(checkout); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
	if list, err := githost.Worktrees(t.Context(), repo); err != nil || len(list) != 1 {
		t.Errorf("worktrees: %+v, %v", list, err)
	}
}

func TestWorktreeArgumentErrors(t *testing.T) {
	newHome(t)
	for _, args := range [][]string{
		{"list", "--space", "w1", "--cwd", "."},
		{"create", "--space", "w1", "--cwd", "."},
		{"create", "--cwd", ""},
		{"open", "--space", "w1"},
		{"open", "--space", "w1", "--path", "a", "--branch", "b"},
		{"open", "--space", "w1", "--cwd", ".", "--branch", "b"},
		{"remove"},
	} {
		ctl(t, "", 2, append([]string{"worktree"}, args...)...)
	}
}
