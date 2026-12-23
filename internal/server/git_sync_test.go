package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func actionDone(c *testClient, method string, params any) api.GitDone {
	var out api.GitDone
	c.must(method, params, &out)
	return out
}

func wantDone(t *testing.T, out api.GitDone) {
	t.Helper()
	if out.Status != api.ActionDone {
		t.Fatalf("not done: %+v", out)
	}
}

func branchNow(t *testing.T, repo string) string {
	t.Helper()
	return strings.TrimSpace(gitOut(t, repo, "rev-parse", "--abbrev-ref", "HEAD"))
}

// remoteRepo gives repo a remote in a folder, pushed and followed, and returns it and a second clone of it.
func remoteRepo(t *testing.T, repo string) (bare, other string) {
	t.Helper()
	bare, other = filepath.Join(t.TempDir(), "bare.git"), filepath.Join(t.TempDir(), "other")
	gitAt(t, filepath.Dir(bare), "init", "-q", "--bare", "-b", "main", bare)
	gitAt(t, repo, "remote", "add", "origin", bare)
	gitAt(t, repo, "push", "-q", "-u", "origin", "main")
	gitAt(t, filepath.Dir(other), "clone", "-q", bare, other)
	for _, set := range [][]string{{"user.name", "o"}, {"user.email", "o@example.invalid"}, {"commit.gpgsign", "false"}} {
		gitAt(t, other, "config", set[0], set[1])
	}
	return bare, other
}

func pushFrom(t *testing.T, dir, name string) {
	t.Helper()
	put(t, filepath.Join(dir, name), name+"\n")
	commitAll(t, dir, name)
	gitAt(t, dir, "push", "-q", "-u", "origin", "HEAD")
}

// hook puts a hook into repo, which git runs with sh on every system.
func hook(t *testing.T, repo, name, script string) {
	t.Helper()
	path := filepath.Join(repo, ".git", "hooks", name)
	put(t, path, "#!/bin/sh\n"+script+"\n")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// followJob reads the job until it ends.
func followJob(c *testClient, job string) (lines []string, last api.GitJob) {
	for from := 0; !last.Done; from = last.Next {
		last = api.GitJob{}
		c.must(api.MethodGitJobRead, api.GitJobRead{Job: job, From: from}, &last)
		lines = append(lines, last.Lines...)
	}
	return lines, last
}

func runSync(c *testClient, method string, params any) ([]string, api.GitJob) {
	var started api.GitStarted
	c.must(method, params, &started)
	return followJob(c, started.Job)
}

func TestBranchCreateAndSwitch(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	wantDone(t, actionDone(c, api.MethodGitBranchCreate, api.GitBranchCreate{GitAt: at, Name: "side"}))
	if got := branchNow(t, repo); got != "side" {
		t.Fatalf("on %q", got)
	}
	for _, name := range []string{"side", "a b", "-x", "@{-1}"} {
		out := actionDone(c, api.MethodGitBranchCreate, api.GitBranchCreate{GitAt: at, Name: name})
		if out.Status != api.ActionFailed || len(out.Output) == 0 {
			t.Errorf("%q gives %+v", name, out)
		}
	}
	put(t, filepath.Join(repo, "kept"), "side\n")
	commitAll(t, repo, "side")
	wantDone(t, actionDone(c, api.MethodGitBranchSwitch, api.GitBranchSwitch{GitAt: at, Name: "main"}))

	put(t, filepath.Join(repo, "kept"), "mine\n")
	out := actionDone(c, api.MethodGitBranchSwitch, api.GitBranchSwitch{GitAt: at, Name: "side"})
	if out.Status != api.ActionFailed || out.Hint != overwriteHint || !slices.Contains(out.Output, "\tkept") {
		t.Fatalf("switch over a change: %+v", out)
	}
	if got := branchNow(t, repo); got != "main" || gitOut(t, repo, "status", "--porcelain") != " M kept\n" {
		t.Fatalf("something changed, on %q", got)
	}
	c.wantCode(api.CodeInvalid, api.MethodGitBranchSwitch, api.GitBranchSwitch{GitAt: at, Name: "nothing"})
}

func TestSwitchToRemoteBranch(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	_, other := remoteRepo(t, repo)
	gitAt(t, other, "checkout", "-q", "-b", "theirs")
	pushFrom(t, other, "new")
	if _, job := runSync(c, api.MethodGitFetch, at); job.Failed {
		t.Fatalf("fetch: %+v", job)
	}
	wantDone(t, actionDone(c, api.MethodGitBranchSwitch, api.GitBranchSwitch{GitAt: at, Name: "origin/theirs", Remote: true}))
	if got := branchNow(t, repo); got != "theirs" {
		t.Fatalf("on %q", got)
	}
}

func TestStashRound(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	c.wantCode(api.CodeInvalid, api.MethodGitStashPush, api.GitStashPush{GitAt: at})
	list := func() (out api.GitStashes) {
		c.must(api.MethodGitStashList, api.GitStashRead{GitAt: at}, &out)
		return out
	}
	use := func(method string, confirm bool) api.GitDone {
		l := list()
		return actionDone(c, method, api.GitStashUse{GitAt: at, Ref: l.Stashes[0].Ref, Revision: l.Revision, Confirm: confirm})
	}
	put(t, filepath.Join(repo, "kept"), "changed\n")
	put(t, filepath.Join(repo, "fresh"), "f\n")
	wantDone(t, actionDone(c, api.MethodGitStashPush, api.GitStashPush{GitAt: at, Message: "for later", Untracked: true}))
	if got := list(); len(got.Stashes) != 1 || !strings.Contains(got.Stashes[0].Message, "for later") {
		t.Fatalf("list: %+v", got)
	}
	if got := gitOut(t, repo, "status", "--porcelain"); got != "" {
		t.Fatalf("left over: %q", got)
	}
	wantDone(t, use(api.MethodGitStashApply, false))
	if out := use(api.MethodGitStashPop, false); out.Status != api.ActionFailed || out.Hint == "" {
		t.Fatalf("pop over the changes: %+v", out)
	}
	l := list()
	c.wantCode(api.CodeInvalid, api.MethodGitStashDrop, api.GitStashUse{GitAt: at, Ref: l.Stashes[0].Ref, Revision: l.Revision})
	c.wantCode(api.CodeInvalid, api.MethodGitStashDrop,
		api.GitStashUse{GitAt: at, Ref: l.Stashes[0].Ref, Revision: "old", Confirm: true})
	wantDone(t, use(api.MethodGitStashDrop, true))
	if got := list(); len(got.Stashes) != 0 {
		t.Fatalf("still there: %+v", got)
	}
}

func TestFetchPullPush(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	_, other := remoteRepo(t, repo)
	pushFrom(t, other, "theirs")
	if lines, job := runSync(c, api.MethodGitFetch, at); job.Failed {
		t.Fatalf("fetch: %v %+v", lines, job)
	}
	if s := statusOf(c, at); s.Behind != 1 {
		t.Fatalf("behind %d", s.Behind)
	}
	main := api.GitSync{GitAt: at, Branch: "main"}
	if lines, job := runSync(c, api.MethodGitPull, main); job.Failed {
		t.Fatalf("pull: %v %+v", lines, job)
	}
	put(t, filepath.Join(repo, "mine"), "m\n")
	commitAll(t, repo, "mine")
	pushFrom(t, other, "more")

	lines, job := runSync(c, api.MethodGitPush, main)
	if !job.Failed || !strings.Contains(job.Hint, "Pull first") || len(lines) == 0 {
		t.Fatalf("push behind: %v %+v", lines, job)
	}
	lines, job = runSync(c, api.MethodGitPull, main)
	if !job.Failed || !strings.Contains(job.Hint, "pull --rebase") {
		t.Fatalf("pull that cannot forward: %v %+v", lines, job)
	}
	gitAt(t, repo, "config", "pull.rebase", "true")
	if lines, job := runSync(c, api.MethodGitPull, main); job.Failed {
		t.Fatalf("pull: %v %+v", lines, job)
	}
	if lines, job := runSync(c, api.MethodGitPush, main); job.Failed {
		t.Fatalf("push: %v %+v", lines, job)
	}
}

func TestSyncHidesCredentialsAndNamesTheNextStep(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	remoteRepo(t, repo)
	put(t, filepath.Join(repo, "mine"), "m\n")
	commitAll(t, repo, "mine")
	hook(t, repo, "pre-push", "echo 'To https://me:hunter2@example.invalid/r?token=abc123' >&2\n"+
		"echo 'fatal: could not read Username' >&2\nexit 1")
	lines, job := runSync(c, api.MethodGitPush, api.GitSync{GitAt: at, Branch: "main"})
	all := strings.Join(lines, "\n")
	if !job.Failed || !strings.Contains(all, "https://***@example.invalid/r?***") {
		t.Fatalf("push: %v %+v", lines, job)
	}
	if strings.Contains(all, "hunter2") || strings.Contains(all, "abc123") {
		t.Fatalf("a secret is in the output: %s", all)
	}
	if !strings.Contains(job.Hint, "ssh-add") {
		t.Fatalf("hint %q", job.Hint)
	}
}

func TestCancelAndOneAtATime(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	remoteRepo(t, repo)
	put(t, filepath.Join(repo, "mine"), "m\n")
	commitAll(t, repo, "mine")
	hook(t, repo, "pre-push", "echo waiting >&2\nsleep 120")
	var started, next api.GitStarted
	c.must(api.MethodGitPush, api.GitSync{GitAt: at, Branch: "main"}, &started)
	var job api.GitJob
	for !slices.Contains(job.Lines, "waiting") {
		job = api.GitJob{}
		c.must(api.MethodGitJobRead, api.GitJobRead{Job: started.Job}, &job)
	}
	c.must(api.MethodGitFetch, at, &next) // waits for the push
	c.must(api.MethodGitJobCancel, api.GitJobRef{Job: started.Job}, nil)
	if _, got := followJob(c, started.Job); !got.Failed || got.Hint != "Cancelled." {
		t.Fatalf("cancelled: %+v", got)
	}
	if lines, got := followJob(c, next.Job); got.Failed {
		t.Fatalf("fetch after it: %v %+v", lines, got)
	}
	c.wantCode(api.CodeNotFound, api.MethodGitJobRead, api.GitJobRead{Job: started.Job})
}

func TestOldDiscardedCopiesGo(t *testing.T) {
	dir := t.TempDir()
	old, fresh := filepath.Join(dir, "old"), filepath.Join(dir, "fresh")
	put(t, filepath.Join(old, "f"), "1")
	put(t, filepath.Join(fresh, "f"), "1")
	past := time.Now().Add(-discardedAge - time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	if err := os.Rename(dir, filepath.Join(state, discardedFolder)); err != nil {
		t.Skip("the folders lie on two file systems")
	}
	New(Options{StateDir: state})
	if _, err := os.Stat(filepath.Join(state, discardedFolder, "old")); !os.IsNotExist(err) {
		t.Errorf("the old copy is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(state, discardedFolder, "fresh", "f")); err != nil {
		t.Errorf("the new copy is gone: %v", err)
	}
}
