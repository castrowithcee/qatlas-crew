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
	src := filepath.Join(root, "third_party", "source")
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
		env := zigBuild(src, "", "", "", "").Env
		if out, err := git(src, env, describe...); err == nil {
			t.Errorf("with GIT_CEILING_DIRECTORIES=%q the build sees the tag %q", set, out)
		}
		if want := string(os.PathListSeparator) + set; set != "" && !strings.Contains(strings.Join(env, "\n"), want+"\n") {
			t.Errorf("the ceiling of the caller is lost: %q", want)
		}
	}
}

func TestStampFollowsTheSource(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stamp := func() string {
		t.Helper()
		name, err := stampName("src", "deps")
		if err != nil {
			t.Fatal(err)
		}
		return name
	}
	write("src/a/x.zig", "one")
	write("deps/y.zig", "one")
	seen := map[string]string{stamp(): "the first source"}
	if _, ok := seen[stamp()]; !ok {
		t.Error("the same source has another stamp")
	}
	for _, change := range []struct {
		what string
		do   func()
	}{
		{"a changed file", func() { write("src/a/x.zig", "two") }},
		{"a changed package", func() { write("deps/y.zig", "two") }},
		{"a new file", func() { write("src/a/.z", "") }},
		{"a renamed file", func() {
			if err := os.Rename("src/a/.z", "src/a/.w"); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		change.do()
		name := stamp()
		if before, ok := seen[name]; ok {
			t.Errorf("%s has the stamp of %s", change.what, before)
		}
		seen[name] = change.what
	}
}

// The patches are kept beside the patched source, so a change of only one of them would go unnoticed.
func TestPatchesAreInTheSource(t *testing.T) {
	root := filepath.Join("..", "..")
	patches, err := filepath.Glob(filepath.Join(root, "third_party", "patches", "libghostty-vt", "*.patch"))
	if err != nil || len(patches) == 0 {
		t.Fatalf("no patches: %v", err)
	}
	src, err := resolve(filepath.Join(root, "third_party", "libghostty-vt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	for _, patch := range patches {
		if patch, err = filepath.Abs(patch); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("git", "apply", "--check", "--reverse", patch)
		// Outside a repository git takes the paths of a patch from the current folder.
		cmd.Dir = src
		cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(src))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s is not in the source: %v: %s", filepath.Base(patch), err, out)
		}
	}
}
