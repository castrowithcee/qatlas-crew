package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestHomeUsesEnv(t *testing.T) {
	root := t.TempDir()
	t.Setenv(EnvHome, root)
	l, err := Home()
	if err != nil || l.Root != root {
		t.Fatalf("Home() = %v, %v; want root %s", l, err, root)
	}
	if got := l.ConfigFile(); got != filepath.Join(root, "config.yaml") {
		t.Fatalf("ConfigFile() = %s", got)
	}
}

func TestHomeDefault(t *testing.T) {
	t.Setenv(EnvHome, "")
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	l, err := Home()
	if err != nil || l.Root != filepath.Join(h, ".qatlas", "crew") {
		t.Fatalf("Home() = %v, %v", l, err)
	}
}

func TestEnsureCreatesPrivateFolders(t *testing.T) {
	l := Layout{Root: filepath.Join(t.TempDir(), "crew")}
	// A looser existing folder is tightened.
	if err := os.MkdirAll(l.State(), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // second call must be a no-op
		if err := l.Ensure(); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range l.Dirs() {
		info, err := os.Stat(d)
		if err != nil || !info.IsDir() {
			t.Fatalf("%s missing: %v", d, err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
			t.Errorf("%s has mode %o, want 700", d, info.Mode().Perm())
		}
	}
}

func TestEnsureFailsWithoutPermission(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a non-root user on Linux or macOS")
	}
	parent := t.TempDir()
	if err := os.Chmod(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(parent, 0o700) })
	if err := (Layout{Root: filepath.Join(parent, "crew")}).Ensure(); err == nil {
		t.Fatal("expected an error for a read-only parent")
	}
}
