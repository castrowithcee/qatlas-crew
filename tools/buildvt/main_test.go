package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildSeesNoTagOfTheRepositoryAround(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Neither the repository of a hook that runs the tests nor the settings of this user.
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(dir string, env []string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	work := filepath.Join(root, "build", "work")
	src := zigBuild("", work, "").Dir
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "x"}, {"tag", "v0.1.0"}} {
		if out, err := git(root, os.Environ(), args...); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	describe := []string{"describe", "--exact-match", "--tags"}
	if out, err := git(src, os.Environ(), describe...); err != nil || out != "v0.1.0" {
		t.Fatalf("without the ceiling: got %q, %v, want the tag", out, err)
	}
	other := t.TempDir()
	for _, set := range []string{"", other} {
		t.Setenv("GIT_CEILING_DIRECTORIES", set)
		env := zigBuild("", work, "").Env
		if out, err := git(src, env, describe...); err == nil {
			t.Errorf("with GIT_CEILING_DIRECTORIES=%q the build sees the tag %q", set, out)
		}
		if want := string(os.PathListSeparator) + set; set != "" && !strings.Contains(strings.Join(env, "\n"), want+"\n") {
			t.Errorf("the ceiling of the caller is lost: %q", want)
		}
	}
}
