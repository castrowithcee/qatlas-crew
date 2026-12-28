//go:build !windows

package session

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestDeleteNamesTheTempFoldersInUse(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "qd") // short enough for a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	s, err := Open(store.Layout{Root: root}, "delete-temp-used")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	dir, err := store.Temp{Dir: s.TempDir(), Session: s.Name()}.Create("pn_1", 4096)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var kept *KeptError
	if err := s.Delete(); !errors.As(err, &kept) || !slices.Equal(kept.Folders, []string{dir}) {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(s.StateDir()); !os.IsNotExist(err) {
		t.Errorf("the session stays: %v", err)
	}
}
