package sentinel

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// hold opens a new file in dir that nothing can remove until release.
func hold(t *testing.T, dir string) (release func()) {
	t.Helper()
	path := filepath.Join(dir, "node.exe")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { _ = windows.CloseHandle(h) }
}

func TestDiscardWaitsForAProgramThatHasJustEnded(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "node")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, hold(t, dir))
	if err := discard(dir); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("left: %v", err)
	}
}

func TestDiscardReportsWhatStays(t *testing.T) {
	dir := t.TempDir()
	defer hold(t, dir)()
	if err := discard(dir); err == nil {
		t.Error("no error for a file in use")
	}
}
