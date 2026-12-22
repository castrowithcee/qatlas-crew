//go:build linux || darwin

package files

import (
	"context"
	"errors"
	"path/filepath"
	"syscall"
	"testing"
)

// Opening a pipe would wait for a writer that never comes.
func TestPipeIsNotOpened(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	tree := open(t, dir)
	if _, err := tree.Read("pipe"); !errors.Is(err, ErrKind) {
		t.Errorf("Read = %v", err)
	}
	if _, _, err := tree.List("pipe"); !errors.Is(err, ErrKind) {
		t.Errorf("List = %v", err)
	}
	if _, err := tree.Search(context.Background(), Query{Text: "x", Content: true}); err != nil {
		t.Error(err)
	}
	if e, _, err := tree.List(""); err != nil || len(e) != 1 || e[0].Kind != KindOther {
		t.Errorf("%+v, %v", e, err)
	}
}
