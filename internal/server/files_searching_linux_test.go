package server

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// niced notes the priority of the threads that list and open.
type niced struct {
	fsys.FS
	mu    *sync.Mutex
	seen  map[string]int
	check func() int
}

func (n niced) note(call string) {
	now := n.check()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.seen[call] = now
}

func (n niced) List(ctx context.Context, name string) (fsys.Listing, error) {
	n.note("list")
	return n.FS.List(ctx, name)
}

func (n niced) Open(ctx context.Context, name string) (fsys.File, error) {
	n.note("open")
	return n.FS.Open(ctx, name)
}

// priority is what the kernel says, which is lower the more a thread gives way.
func priority() int {
	p, err := unix.Getpriority(unix.PRIO_PROCESS, 0)
	if err != nil {
		return -1
	}
	return p
}

func TestSearchHasLowPriority(t *testing.T) {
	usual := priority()
	if usual <= 1 {
		t.Skip("the test itself has the lowest priority")
	}
	seen := niced{mu: &sync.Mutex{}, seen: map[string]int{}, check: priority}
	old := scanFiles
	scanFiles = func(f fsys.FS) fsys.FS { seen.FS = f; return seen }
	t.Cleanup(func() { scanFiles = old })
	dir := t.TempDir()
	put(t, filepath.Join(dir, "d", "a"), "a")
	c := searchClient(t)
	searched(c, startSearch(c, api.FileSearchStart{FilesAt: api.FilesAt{Root: dir}, Query: "a", Content: true}))
	seen.mu.Lock()
	defer seen.mu.Unlock()
	if len(seen.seen) != 2 || seen.seen["list"] >= usual || seen.seen["open"] >= usual {
		t.Errorf("usual %d, searching %v", usual, seen.seen)
	}
}
