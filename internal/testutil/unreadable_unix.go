//go:build !windows

package testutil

import (
	"os"
	"testing"
)

// DenyRead takes the right to read the file name away until the test ends. It skips the test for root, who may read
// everything.
func DenyRead(t testing.TB, name string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root may read every file")
	}
	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(name, info.Mode().Perm()) })
}
