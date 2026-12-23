package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// gitOut runs a git that reads and returns what it says.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}

// changeSpace is gitSpace on a server that keeps state, in a repository with its own identity and no global settings.
func changeSpace(t *testing.T, change ...func(*Options)) (c *testClient, at api.GitAt, repo, state string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	repo = filepath.Join(dir, "a")
	gitAt(t, repo, "init", "-q", "-b", "main")
	for _, set := range [][]string{{"user.name", "t"}, {"user.email", "t@example.invalid"}, {"commit.gpgsign", "false"},
		{"core.autocrlf", "false"}} {
		gitAt(t, repo, "config", set[0], set[1])
	}
	put(t, filepath.Join(repo, "kept"), "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n")
	commitAll(t, repo, "first")
	state = t.TempDir()
	s := startServerWithOptions(t, func(o *Options) {
		o.StateDir = state
		for _, fn := range change {
			fn(o)
		}
	})
	c, _ = s.attach(80, 24)
	return c, api.GitAt{Space: c.space(api.Launch{Dir: dir}).Space, Repo: "a"}, repo, state
}

func statusOf(c *testClient, at api.GitAt) api.GitStatus {
	var s api.GitStatus
	c.must(api.MethodGitStatus, api.GitStatusRead{GitAt: at}, &s)
	return s
}

func changeOf(t *testing.T, c *testClient, at api.GitAt, path string) api.GitChange {
	t.Helper()
	s := statusOf(c, at)
	i := slices.IndexFunc(s.Changes, func(ch api.GitChange) bool { return ch.Path == path })
	if i < 0 {
		t.Fatalf("no change %q in %+v", path, s.Changes)
	}
	return s.Changes[i]
}

func diffOf(c *testClient, at api.GitAt, path string, staged bool) api.GitDiff {
	var d api.GitDiff
	c.must(api.MethodGitDiff, api.GitDiffRead{GitAt: at, Path: path, Staged: staged}, &d)
	return d
}

// pick names the lines of d that read as one of want.
func pick(d api.GitDiff, want ...string) (out []api.GitPick) {
	for h, hunk := range d.Hunks {
		for l, line := range hunk.Lines {
			if slices.Contains(want, line) {
				out = append(out, api.GitPick{Hunk: h, Line: l})
			}
		}
	}
	return out
}

func commitNow(c *testClient, at api.GitAt, message string, amend, rewrite bool) api.GitCommitted {
	var out api.GitCommitted
	c.must(api.MethodGitCommitCreate, api.GitCommitCreate{
		GitAt: at, Message: message, Staged: statusOf(c, at).Staged, Amend: amend, Rewrite: rewrite,
	}, &out)
	return out
}

func TestGitStagedLinesBecomeTheCommit(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	kept := filepath.Join(repo, "kept")
	put(t, kept, "1\ntwo\n3\n4\n5\n6\n7\n8\n9\n10\neleven\n12\nnew\n")
	d := diffOf(c, at, "kept", false)
	c.must(api.MethodGitLines, api.GitLines{GitAt: at, Path: "kept", Revision: d.Revision,
		Lines: pick(d, "-2", "+two", "+new")}, nil)
	// One line goes back again.
	back := diffOf(c, at, "kept", true)
	c.must(api.MethodGitLines, api.GitLines{GitAt: at, Path: "kept", Staged: true, Revision: back.Revision,
		Lines: pick(back, "+new")}, nil)

	got := commitNow(c, at, "Say two\n\nAnd nothing else.", false, false)
	if got.Status != api.CommitDone || !strings.Contains(got.Summary, "Say two") {
		t.Fatalf("commit: %+v", got)
	}
	if have := gitOut(t, repo, "show", "HEAD:kept"); have != "1\ntwo\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n" {
		t.Errorf("committed: %q", have)
	}
	if have := gitOut(t, repo, "log", "-1", "--format=%B"); strings.TrimSpace(have) != "Say two\n\nAnd nothing else." {
		t.Errorf("message: %q", have)
	}
	rest := diffOf(c, at, "kept", false)
	if len(pick(rest, "-11", "+eleven", "+new")) != 3 {
		t.Errorf("the rest: %+v", rest.Hunks)
	}
	if b, _ := os.ReadFile(kept); string(b) != "1\ntwo\n3\n4\n5\n6\n7\n8\n9\n10\neleven\n12\nnew\n" {
		t.Errorf("the working tree changed: %q", b)
	}
}

func TestGitRefusesWhatWasNotShown(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	put(t, filepath.Join(repo, "kept"), "other\n")
	d, ch, status := diffOf(c, at, "kept", false), changeOf(t, c, at, "kept"), statusOf(c, at)
	put(t, filepath.Join(repo, "kept"), "something else\n")
	c.wantCode(api.CodeInvalid, api.MethodGitLines, api.GitLines{GitAt: at, Path: "kept", Revision: d.Revision,
		Lines: pick(d, "+other")})
	c.wantCode(api.CodeInvalid, api.MethodGitStage, api.GitFiles{GitAt: at, Path: "kept", Revision: ch.Revision})
	c.wantCode(api.CodeInvalid, api.MethodGitStage, api.GitFiles{GitAt: at, All: true, Revision: status.Revision})
	c.wantCode(api.CodeInvalid, api.MethodGitDiscard, api.GitDiscard{GitAt: at, Path: "kept", Revision: ch.Revision, Confirm: true})
	if out := gitOut(t, repo, "diff", "--cached", "--name-only"); out != "" {
		t.Errorf("staged: %q", out)
	}
	gitAt(t, repo, "add", "kept")
	c.wantCode(api.CodeInvalid, api.MethodGitCommitCreate, api.GitCommitCreate{GitAt: at, Message: "x", Staged: status.Staged})
}

func TestGitStageAllAndBack(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	put(t, filepath.Join(repo, "kept"), "other\n")
	put(t, filepath.Join(repo, "new file"), "n\n")
	c.must(api.MethodGitStage, api.GitFiles{GitAt: at, All: true, Revision: statusOf(c, at).Revision}, nil)
	if out := gitOut(t, repo, "diff", "--cached", "--name-only"); out != "kept\nnew file\n" {
		t.Errorf("staged: %q", out)
	}
	c.must(api.MethodGitUnstage, api.GitFiles{GitAt: at, Path: "kept", Revision: changeOf(t, c, at, "kept").Revision}, nil)
	c.must(api.MethodGitUnstage, api.GitFiles{GitAt: at, All: true, Revision: statusOf(c, at).Staged}, nil)
	if out := gitOut(t, repo, "diff", "--cached", "--name-only"); out != "" {
		t.Errorf("staged: %q", out)
	}
}

func TestGitDiscardNeedsConfirm(t *testing.T) {
	c, at, repo, state := changeSpace(t)
	put(t, filepath.Join(repo, "kept"), "lost\n")
	put(t, filepath.Join(repo, "new"), "also\n")
	ch := changeOf(t, c, at, "kept")
	c.wantCode(api.CodeInvalid, api.MethodGitDiscard, api.GitDiscard{GitAt: at, Path: "kept", Revision: ch.Revision})
	if b, _ := os.ReadFile(filepath.Join(repo, "kept")); string(b) != "lost\n" {
		t.Fatalf("discarded without confirm: %q", b)
	}
	for _, path := range []string{"kept", "new"} {
		c.must(api.MethodGitDiscard, api.GitDiscard{GitAt: at, Path: path, Revision: changeOf(t, c, at, path).Revision, Confirm: true}, nil)
	}
	if out := gitOut(t, repo, "status", "--porcelain"); out != "" {
		t.Errorf("status: %q", out)
	}
	copies, _ := filepath.Glob(filepath.Join(state, discardedFolder, "*", "*"))
	if len(copies) != 2 {
		t.Errorf("copies: %q", copies)
	}
}

func TestGitAmend(t *testing.T) {
	c, at, repo, _ := changeSpace(t)
	var last api.GitLast
	c.must(api.MethodGitCommitLast, at, &last)
	if last.Message != "first" || last.Published {
		t.Fatalf("last: %+v", last)
	}
	if got := commitNow(c, at, "better", true, false); got.Status != api.CommitDone {
		t.Fatalf("amend: %+v", got)
	}
	gitAt(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	c.must(api.MethodGitCommitLast, at, &last)
	if got := commitNow(c, at, "rewritten", true, false); !last.Published || got.Status != api.CommitPublished {
		t.Fatalf("amend of a pushed commit: %+v %+v", last, got)
	}
	if got := gitOut(t, repo, "log", "--format=%s"); got != "better\n" {
		t.Errorf("history: %q", got)
	}
	if got := commitNow(c, at, "rewritten", true, true); got.Status != api.CommitDone {
		t.Fatalf("amend: %+v", got)
	}
}

func TestGitCommitThatFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hooks are shell scripts that open a Unix terminal")
	}
	for name, one := range map[string]struct{ hook, output, hint string }{
		"a hook refuses": {"echo no tabs please\necho second line >&2\nexit 1", "second line", ""},
		"a hook asks":    {"read x </dev/tty || { echo 'no passphrase' >&2; exit 1; }", "no passphrase", "pane"},
	} {
		t.Run(name, func(t *testing.T) {
			c, at, repo, _ := changeSpace(t)
			if err := os.WriteFile(filepath.Join(repo, ".git", "hooks", "pre-commit"), []byte("#!/bin/sh\n"+one.hook+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(repo, "kept"), "other\n")
			gitAt(t, repo, "add", "kept")
			got := commitNow(c, at, "x", false, false)
			if got.Status != api.CommitFailed || !strings.Contains(strings.Join(got.Output, "\n"), one.output) ||
				!strings.Contains(got.Hint, one.hint) {
				t.Errorf("commit: %+v", got)
			}
		})
	}
}

// startServerWithOptions is startServer with other options.
func startServerWithOptions(t *testing.T, change func(*Options)) *testServer {
	t.Helper()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	return serveOn(t, newFake(), addr, l, nil, change)
}
