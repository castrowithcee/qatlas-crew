package files

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSweep(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old := now.Add(-2 * leftoverAge)
	put := func(name string, when time.Time) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, when, when); err != nil {
			t.Fatal(err)
		}
		return p
	}
	left := put(filepath.Base(partName("a")), old)
	kept := []string{
		put(filepath.Base(partName("a")), now), // may still be in use
		put(".qcrew-copy-mine.tmp", old),       // not a name of ours
		put("other.tmp", old),
	}
	link := filepath.Join(dir, filepath.Base(partName("a")))
	if err := os.Symlink(kept[2], link); err == nil {
		kept = append(kept, link)
	}
	tree, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tree.Close() }()
	tree.Sweep(".", now) // as path.Dir names the folder itself
	if _, err := os.Lstat(left); !os.IsNotExist(err) {
		t.Errorf("the leftover is still there: %v", err)
	}
	for _, p := range kept {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("removed: %v", err)
		}
	}
}
