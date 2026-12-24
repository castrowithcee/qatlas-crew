//go:build linux || darwin

package vt

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// sharedMemory makes an object of a page, as programs do.
func sharedMemory(t *testing.T, content []byte) string {
	t.Helper()
	name := fmt.Sprintf("/crew-test-%x", rand.Uint32())
	page := make([]byte, 4096)
	copy(page, content)
	makeShm(t, name, page)
	return name
}

func TestSourcesSharedMemory(t *testing.T) {
	e := imageEmulator(t)
	name := sharedMemory(t, six)
	shown(t, e, rgb+",t=s", name, six)
	// The protocol has the terminal remove it.
	refused(t, e, rgb+",t=s", name)
	shown(t, e, rgb+",t=s,O=2,S=6", sharedMemory(t, append([]byte{9, 9}, six...)), six)
	refused(t, e, rgb+",t=s,S=100000", sharedMemory(t, six))
}
