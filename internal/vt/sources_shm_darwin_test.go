package vt

import "testing"

func makeShm(t *testing.T, name string, content []byte) {
	t.Helper()
	if err := createShm(name, content); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { shmUnlink(name) })
}
