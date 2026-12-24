package vt

import (
	"os"
	"strings"
	"testing"
)

func makeShm(t *testing.T, name string, content []byte) {
	t.Helper()
	path := putFile(t, shmDir+strings.TrimPrefix(name, "/"), content)
	t.Cleanup(func() { _ = os.Remove(path) })
}
