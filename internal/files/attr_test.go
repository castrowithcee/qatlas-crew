//go:build !windows

package files

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSaveKeepsAttributes(t *testing.T) {
	// The owner may read and write, user 12345 and the group may read.
	list := []byte{2, 0, 0, 0,
		1, 0, 6, 0, 255, 255, 255, 255, 2, 0, 4, 0, 57, 48, 0, 0, 4, 0, 4, 0, 255, 255, 255, 255,
		16, 0, 4, 0, 255, 255, 255, 255, 32, 0, 0, 0, 255, 255, 255, 255}
	for name, value := range map[string][]byte{"user.qcrew": []byte("kept"), accessList: list} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "a.txt")
			if err := os.WriteFile(file, []byte("old\n"), 0o640); err != nil {
				t.Fatal(err)
			}
			if err := unix.Setxattr(file, name, value, 0); err != nil {
				t.Skip("not on this file system:", err)
			}
			tree, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tree.Close() }()
			if _, err := tree.Save("a.txt", Edit{Text: "new\n", Encoding: "utf-8", Revision: hashOf([]byte("old\n"))}); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, 100)
			n, err := unix.Getxattr(file, name, got)
			if err != nil || !bytes.Equal(got[:n], value) {
				t.Errorf("got %v, %v", got[:max(n, 0)], err)
			}
		})
	}
}
