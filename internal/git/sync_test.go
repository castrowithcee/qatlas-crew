package git_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/git"
)

// shared makes a repository whose branch main follows the one of a bare repository beside it, and a second clone in which
// someone else works.
func shared(t *testing.T) (root, other string) {
	t.Helper()
	root = newRepo(t)
	home := filepath.Dir(root)
	gitIn(t, home, "config", "--global", "user.name", "Test")
	gitIn(t, home, "config", "--global", "user.email", "test@example.com")
	commitFile(t, root, "file", "1\n")
	gitIn(t, home, "clone", "-q", "--bare", root, "far")
	gitIn(t, root, "remote", "add", "origin", filepath.Join(home, "far"))
	gitIn(t, root, "fetch", "-q")
	gitIn(t, root, "branch", "-q", "--set-upstream-to=origin/main")
	gitIn(t, home, "clone", "-q", "far", "other")
	return root, filepath.Join(home, "other")
}

func commitFile(t *testing.T, root, name, text string) {
	t.Helper()
	put(t, root, name, text)
	commit(t, root, name+" "+strings.TrimSpace(text))
}

// push commits in other and pushes that.
func push(t *testing.T, other, name, text string) {
	t.Helper()
	commitFile(t, other, name, text)
	gitIn(t, other, "push", "-q")
}

func subject(t *testing.T, root, at string) string {
	t.Helper()
	return strings.TrimSpace(gitIn(t, root, "log", "-1", "--format=%s", at))
}

type heard struct{ lines []string }

func (h *heard) report() git.Report {
	return git.Report{Say: func(line string) { h.lines = append(h.lines, line) }}
}

func TestFetchAndPull(t *testing.T) {
	root, other := shared(t)
	push(t, other, "file", "2\n")
	var h heard
	if err := git.Fetch(t.Context(), root, h.report()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(h.lines, "\n"), "origin/main") || subject(t, root, "main") != "file 1" || subject(t, root, "origin/main") != "file 2" {
		t.Errorf("git said %q", h.lines)
	}
	if err := git.Pull(t.Context(), root, "main", git.Report{}); err != nil || subject(t, root, "main") != "file 2" {
		t.Errorf("main has %q, %v", subject(t, root, "main"), err)
	}
	if err := git.Pull(t.Context(), root, "topic", git.Report{}); !errors.Is(err, git.ErrMoved) {
		t.Errorf("a branch that is not checked out gives %v", err)
	}
	gitIn(t, root, "checkout", "-qb", "alone")
	if err := git.Pull(t.Context(), root, "alone", git.Report{}); !errors.Is(err, git.ErrNoUpstream) {
		t.Errorf("a branch that follows none gives %v", err)
	}
	if err := git.Fetch(t.Context(), newRepo(t), git.Report{}); !errors.Is(err, git.ErrNoRemote) {
		t.Errorf("no remote gives %v", err)
	}
}

// TestPullOfTwoSides joins nothing without a setting, and as the setting says with one.
func TestPullOfTwoSides(t *testing.T) {
	root, other := shared(t)
	push(t, other, "theirs", "1\n")
	commitFile(t, root, "mine", "1\n")
	before := gitIn(t, root, "rev-parse", "HEAD")
	err := git.Pull(t.Context(), root, "main", git.Report{})
	if after := gitIn(t, root, "rev-parse", "HEAD"); !errors.Is(err, git.ErrDiverged) || after != before || gitIn(t, root, "status", "--porcelain") != "" {
		t.Errorf("without a setting: %v", err)
	}
	far := filepath.Join(filepath.Dir(root), "far")
	if err := os.Rename(far, far+"2"); err != nil {
		t.Fatal(err)
	}
	if err := git.Pull(t.Context(), root, "main", git.Report{}); err == nil || errors.Is(err, git.ErrDiverged) {
		t.Errorf("a remote that is gone gives %v", err)
	}
	if err := os.Rename(far+"2", far); err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "config", "branch.main.rebase", "interactive")
	if err := git.Pull(t.Context(), root, "main", git.Report{}); err != nil {
		t.Fatal(err)
	}
	if got := gitIn(t, root, "log", "--format=%s"); got != "mine 1\ntheirs 1\nfile 1\nfirst\n" {
		t.Errorf("rebased: %q", got)
	}
	gitIn(t, root, "config", "--unset", "branch.main.rebase")
	gitIn(t, root, "config", "pull.rebase", "false")
	push(t, other, "theirs", "2\n")
	if err := git.Pull(t.Context(), root, "main", git.Report{}); err != nil || !strings.HasPrefix(subject(t, root, "HEAD"), "Merge branch") {
		t.Errorf("merged: %q, %v", subject(t, root, "HEAD"), err)
	}
}

// TestPullNamesTheFiles keeps a change the remote has another one for.
func TestPullNamesTheFiles(t *testing.T) {
	root, other := shared(t)
	push(t, other, "file", "2\n")
	putAll(t, root, map[string]string{"file": "mine\n"})
	for _, rebase := range []string{"", "false", "true"} {
		if rebase != "" {
			gitIn(t, root, "config", "pull.rebase", rebase)
		}
		err := git.Pull(t.Context(), root, "main", git.Report{})
		if err == nil || !strings.Contains(err.Error(), "\n\tfile") {
			t.Errorf("pull.rebase %q: got %v", rebase, err)
		}
		if text, err := os.ReadFile(filepath.Join(root, "file")); err != nil || string(text) != "mine\n" {
			t.Errorf("the file holds %q, %v", text, err)
		}
	}
}

func TestPush(t *testing.T) {
	root, other := shared(t)
	commitFile(t, root, "file", "2\n")
	if err := git.Push(t.Context(), root, "main", git.Report{}); err != nil || subject(t, root, "origin/main") != "file 2" {
		t.Fatalf("the remote has %q, %v", subject(t, root, "origin/main"), err)
	}
	// Someone else was faster, and the configuration would push by force.
	gitIn(t, other, "pull", "-q")
	push(t, other, "file", "3\n")
	commitFile(t, root, "file", "4\n")
	gitIn(t, root, "config", "remote.origin.push", "+refs/heads/*:refs/heads/*")
	if err := git.Push(t.Context(), root, "main", git.Report{}); !errors.Is(err, git.ErrRejected) || subject(t, other, "origin/main") != "file 3" {
		t.Errorf("got %v", err)
	}
	gitIn(t, root, "config", "remote.origin.mirror", "true")
	if err := git.Push(t.Context(), root, "main", git.Report{}); err == nil {
		t.Error("a mirror was pushed")
	}
	if got := strings.TrimSpace(gitIn(t, filepath.Join(filepath.Dir(root), "far"), "log", "-1", "--format=%s", "main")); got != "file 3" {
		t.Errorf("the remote has %q", got)
	}
}

func TestPushOfANewBranch(t *testing.T) {
	root, _ := shared(t)
	if err := git.NewBranch(t.Context(), root, "topic/one"); err != nil {
		t.Fatal(err)
	}
	if err := git.Push(t.Context(), root, "topic/one", git.Report{}); err != nil {
		t.Fatal(err)
	}
	if got := gitIn(t, root, "rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/topic/one\n" {
		t.Errorf("the branch follows %q", got)
	}
	gitIn(t, root, "checkout", "-qb", "two", "origin/main")
	if err := git.Push(t.Context(), root, "two", git.Report{}); !errors.Is(err, git.ErrOtherName) {
		t.Errorf("a branch that follows main gives %v", err)
	}
	gitIn(t, root, "remote", "add", "fork", filepath.Join(filepath.Dir(root), "other"))
	gitIn(t, root, "config", "remote.pushDefault", "fork")
	if err := git.Push(t.Context(), root, "two", git.Report{}); err != nil {
		t.Error(err)
	}
	if got := gitIn(t, filepath.Join(filepath.Dir(root), "other"), "branch", "--list", "two"); got != "  two\n" {
		t.Errorf("the fork has %q", got)
	}
	gitIn(t, root, "config", "--unset", "remote.pushDefault")
	gitIn(t, root, "remote", "rename", "origin", "up")
	gitIn(t, root, "checkout", "-q", "--no-track", "-b", "three")
	if err := git.Push(t.Context(), root, "three", git.Report{}); !errors.Is(err, git.ErrWhichRemote) {
		t.Errorf("two remotes give %v", err)
	}
}

// TestHooksOfAPush lets a hook refuse a push, as in a shell.
func TestHooksOfAPush(t *testing.T) {
	root, _ := shared(t)
	commitFile(t, root, "file", "2\n")
	putAll(t, root, map[string]string{".git/hooks/pre-push": "#!/bin/sh\necho 'not today'\nexit 1\n"})
	if err := os.Chmod(filepath.Join(root, ".git/hooks/pre-push"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := git.Push(t.Context(), root, "main", git.Report{})
	if err == nil || !strings.Contains(err.Error(), "not today") || errors.Is(err, git.ErrRejected) {
		t.Errorf("got %v", err)
	}
}

// fakeSSH puts a program named ssh in the path that runs script. Where Windows has no sh for it, the test is skipped.
func fakeSSH(t *testing.T, home, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a script as ssh needs a Unix shell")
	}
	putAll(t, home, map[string]string{"bin/ssh": "#!/bin/sh\n" + script + "\n"})
	if err := os.Chmod(filepath.Join(home, "bin/ssh"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(home, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestNothingAsks wants a password nobody gave. Neither git nor a program for passwords may wait for one.
func TestNothingAsks(t *testing.T) {
	root, _ := shared(t)
	home := filepath.Dir(root)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	proof := filepath.Join(home, "asked")
	ask := script(t, home, "ask", ": >'"+filepath.ToSlash(proof)+"'\nexec sleep 60")
	t.Setenv("GIT_ASKPASS", ask)
	t.Setenv("SSH_ASKPASS", ask)
	gitIn(t, root, "config", "core.askPass", ask)
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	gitIn(t, root, "remote", "set-url", "origin", server.URL+"/tool")
	for name, do := range map[string]func() error{
		"fetch": func() error { return git.Fetch(ctx, root, git.Report{}) },
		"pull":  func() error { return git.Pull(ctx, root, "main", git.Report{}) },
		"push":  func() error { return git.Push(ctx, root, "main", git.Report{}) },
	} {
		var refused *git.Error
		if err := do(); !errors.As(err, &refused) || refused.Kind != nil {
			t.Errorf("%s gives %v", name, err)
		}
	}
	// An ssh that could ask would do so with the terminal or with the program for passwords.
	fakeSSH(t, home, `(exec </dev/tty) 2>/dev/null && exec sleep 60; test -z "$SSH_ASKPASS" || exec "$SSH_ASKPASS"; echo "Permission denied" >&2; exit 255`)
	gitIn(t, root, "remote", "set-url", "origin", "git@example.com:tool")
	if err := git.Fetch(ctx, root, git.Report{}); err == nil || !strings.Contains(err.Error(), "Permission denied") {
		t.Errorf("ssh gives %v", err)
	}
	if _, err := os.Stat(proof); err == nil {
		t.Error("a program asked for a password")
	}
}

// TestSSHKeepsTheCommandOfThePerson refuses questions of the default ssh, and leaves every ssh command that a person set.
func TestSSHKeepsTheCommandOfThePerson(t *testing.T) {
	root, _ := shared(t)
	home := filepath.Dir(root)
	seen := filepath.Join(home, "seen")
	fakeSSH(t, home, `echo "$@" >'`+filepath.ToSlash(seen)+`'; echo "Permission denied" >&2; exit 255`)
	gitIn(t, root, "remote", "set-url", "origin", "git@example.com:tool")
	args := func() string {
		t.Helper()
		defer os.Remove(seen)
		return readFile(t, seen)
	}
	if err := git.Fetch(t.Context(), root, git.Report{}); err == nil || !strings.Contains(args(), "BatchMode=yes") {
		t.Errorf("without a command of the person: %v", err)
	}
	mine := script(t, home, "mine", `echo "mine $@" >'`+filepath.ToSlash(seen)+`'; exit 255`)
	gitIn(t, root, "config", "core.sshCommand", mine)
	_ = git.Fetch(t.Context(), root, git.Report{})
	if got := args(); !strings.HasPrefix(got, "mine ") || strings.Contains(got, "BatchMode") {
		t.Errorf("core.sshCommand: %q", got)
	}
	gitIn(t, root, "config", "--unset", "core.sshCommand")
	t.Setenv("GIT_SSH_COMMAND", mine)
	_ = git.Fetch(t.Context(), root, git.Report{})
	if got := args(); !strings.HasPrefix(got, "mine ") || strings.Contains(got, "BatchMode") {
		t.Errorf("GIT_SSH_COMMAND: %q", got)
	}
}

// TestFetchStops stops a fetch whose remote never answers.
func TestFetchStops(t *testing.T) {
	root, _ := shared(t)
	home := filepath.Dir(root)
	started := filepath.Join(home, "started")
	fakeSSH(t, home, "echo $$ >'"+filepath.ToSlash(started)+"'; exec sleep 60")
	gitIn(t, root, "remote", "set-url", "origin", "git@example.com:tool")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ended := make(chan error, 1)
	go func() { ended <- git.Fetch(ctx, root, git.Report{}) }()
	deadline := time.Now().Add(10 * time.Second)
	var pid int
	for pid == 0 {
		// Only a line with its break is whole.
		text, _ := os.ReadFile(started)
		if strings.HasSuffix(string(text), "\n") {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(text)))
		}
		if pid == 0 && time.Now().After(deadline) {
			t.Fatal("ssh did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	// ssh is a child of git: it is gone too, not left to run out its minute.
	proc, _ := os.FindProcess(pid)
	for deadline = time.Now().Add(10 * time.Second); proc.Signal(syscall.Signal(0)) == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			proc.Kill()
			t.Fatal("ssh outlived the stop")
		}
	}
}

// branched is shared with another branch topic/one on the remote.
func branched(t *testing.T) string {
	t.Helper()
	root, other := shared(t)
	gitIn(t, other, "checkout", "-qb", "topic/one")
	commitFile(t, other, "file", "2\n")
	gitIn(t, other, "push", "-q", "--set-upstream", "origin", "topic/one")
	gitIn(t, root, "fetch", "-q")
	gitIn(t, root, "remote", "set-head", "origin", "main")
	return root
}

func branches(t *testing.T, root string) map[string]git.Branch {
	t.Helper()
	list, err := git.Branches(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]git.Branch{}
	for _, b := range list {
		out[b.Name] = b
	}
	return out
}

func TestBranchesOfBothSides(t *testing.T) {
	got := branches(t, branched(t))
	if b := got["main"]; len(got) != 3 || !b.Current || b.Remote || b.Upstream != "origin/main" || b.Subject != "file 1" || time.Since(b.When) > time.Hour {
		t.Errorf("got %+v", got)
	}
	if far := got["origin/topic/one"]; !far.Remote || far.Local != "topic/one" {
		t.Errorf("got %+v", far)
	}
}

func TestSwitch(t *testing.T) {
	root := branched(t)
	far := branches(t, root)["origin/topic/one"]
	putAll(t, root, map[string]string{"file": "mine\n"})
	if err := git.Switch(t.Context(), root, far); err == nil || !strings.Contains(err.Error(), "\n\tfile\n") {
		t.Errorf("a switch over a change gives %v", err)
	}
	gitIn(t, root, "checkout", "-q", "file")
	if err := git.Switch(t.Context(), root, far); err != nil {
		t.Fatal(err)
	}
	if b := branches(t, root)["topic/one"]; !b.Current || b.Upstream != "origin/topic/one" {
		t.Errorf("got %+v", b)
	}
	// A file of the same name is no reason to restore that.
	putAll(t, root, map[string]string{"main": "1\n"})
	if err := git.Switch(t.Context(), root, git.Branch{Name: "main"}); err != nil || !branches(t, root)["main"].Current {
		t.Errorf("back on main: %v", err)
	}
}

func TestNoBranchIsAnOption(t *testing.T) {
	root := branched(t)
	putAll(t, root, map[string]string{"file": "mine\n"})
	for _, name := range []string{"main", "-f", "two words", "@{-1}", "HEAD", "a*b", "-"} {
		if git.NewBranch(t.Context(), root, name) == nil {
			t.Errorf("%q became a branch", name)
		}
	}
	if git.Switch(t.Context(), root, git.Branch{Name: "-f"}) == nil {
		t.Error("an option passed for a branch")
	}
	if git.Switch(t.Context(), root, git.Branch{Name: "origin/x", Local: "--orphan", Remote: true}) == nil {
		t.Error("an option passed for the local branch")
	}
	for name, do := range map[string]func() error{
		"pull": func() error { return git.Pull(t.Context(), root, "-f", git.Report{}) },
		"push": func() error { return git.Push(t.Context(), root, "--mirror", git.Report{}) },
	} {
		if do() == nil {
			t.Errorf("%s took an option for a branch", name)
		}
	}
	if text, err := os.ReadFile(filepath.Join(root, "file")); err != nil || string(text) != "mine\n" {
		t.Errorf("the file holds %q, %v", text, err)
	}
}

// TestRevisionsAreNoOptions gives the reading calls what would write a file if git read it as an option.
func TestRevisionsAreNoOptions(t *testing.T) {
	root := newRepo(t)
	out := filepath.Join(t.TempDir(), "out")
	option := "--output=" + filepath.ToSlash(out)
	_, err1 := git.Log(t.Context(), root, option, "", 0, 10)
	_, err2 := git.Touched(t.Context(), root, option, "")
	_, err3 := git.Touched(t.Context(), root, "HEAD", option)
	_, err4 := git.CompareCommit(t.Context(), root, option, "", git.Change{Path: "a.txt"})
	for i, err := range []error{err1, err2, err3, err4} {
		if err == nil {
			t.Errorf("call %d took an option for a revision", i+1)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("an option wrote a file")
	}
}
