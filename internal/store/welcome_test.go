package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGreetOnce(t *testing.T) {
	l := Layout{Root: filepath.Join(t.TempDir(), "crew")}
	if !l.Unused() {
		t.Error("a home that does not exist is used")
	}
	if l.Greet() {
		t.Error("greeted without a place to remember it")
	}
	if err := l.Ensure(); err != nil {
		t.Fatal(err)
	}
	if !l.Unused() {
		t.Error("an empty home is used")
	}
	if !l.Greet() {
		t.Error("not greeted")
	}
	if l.Unused() || l.Greet() {
		t.Error("greeted twice")
	}
	if err := ReadState(filepath.Join(l.State(), welcomeFile), 1, new(struct{})); err != nil {
		t.Error(err)
	}
}

func TestAHomeWithSessionsIsUsed(t *testing.T) {
	l := Layout{Root: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(l.State(), "sessions", "default"), 0o700); err != nil {
		t.Fatal(err)
	}
	if l.Unused() {
		t.Error("a home with a session is unused")
	}
}

func TestNoGreetingInAReadOnlyHome(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("folder rights do not hold here")
	}
	l := Layout{Root: t.TempDir()}
	if err := l.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(l.State(), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(l.State(), 0o700) })
	if !l.Unused() || l.Greet() {
		t.Error("greeted without remembering it")
	}
}
