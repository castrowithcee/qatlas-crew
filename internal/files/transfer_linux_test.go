package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// twoDisks are folders on two real file systems, as paths below "/".
func twoDisks(t *testing.T) (from, to string) {
	t.Helper()
	from = t.TempDir()
	other, err := os.MkdirTemp("/dev/shm", "qcrew-test-")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(other) })
	if err := os.Rename(t.TempDir(), filepath.Join(other, "x")); !errors.Is(err, syscall.EXDEV) {
		t.Skip("only one file system: ", err)
	}
	return from[1:], other[1:]
}

func wantModes(t *testing.T, dir string, modes map[string]os.FileMode) {
	t.Helper()
	for name, mode := range modes {
		if info, err := os.Lstat(filepath.Join(dir, name)); err != nil || info.Mode() != mode {
			t.Errorf("%s is %v, want %v: %v", name, info, mode, err)
		}
	}
}

func TestTransferToAnotherDiskAndBack(t *testing.T) {
	ownTrash(t)
	from, to := twoDisks(t)
	root := open(t, "/")
	put(t, "/", from+"/d/in/a", strings.Repeat("a", 3<<20))
	put(t, "/", from+"/d/run", "run")
	put(t, "/", from+"/d/shut/x", "x")
	symlink(t, "in/a", "/"+from+"/d/link")
	put(t, "/", to+"/d/kept", "kept")
	attribute := unix.Setxattr("/"+from+"/d/run", "user.qcrew", []byte("v"), 0)
	modes := map[string]os.FileMode{"d/run": 0o750, "d/shut": 0o700 | os.ModeDir, "d/in/a": 0o440}
	for name, mode := range modes {
		if err := os.Chmod(filepath.Join("/", from, name), mode.Perm()); err != nil {
			t.Fatal(err)
		}
	}
	before, there := content(t, "/"+from), content(t, "/"+to)

	order := TransferOrder{From: "/", To: "/", Into: to, Paths: []string{from + "/d"}, Move: true, Taken: Replace, Asked: []string{"d"}}
	tr, out := carry(t, order)
	if out.all(t); tr.items[0].kit == nil || !tr.items[0].apart["/"+from+"/d/run"] {
		t.Error("it did not have to copy")
	}
	if _, err := os.Lstat("/" + from + "/d"); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the original stays", err)
	}
	value := make([]byte, 8)
	if n, err := unix.Getxattr("/"+to+"/d/run", "user.qcrew", value); attribute == nil && (err != nil || string(value[:n]) != "v") {
		t.Errorf("the attribute is %q, %v", value[:max(n, 0)], err)
	}
	wantModes(t, "/"+to, modes)
	if got := back(root, out.Change, false); got[to+"/d"] != nil || !out.Change.Done() {
		t.Error(got)
	}
	if after := content(t, "/"+from); after != before {
		t.Error("not all is back")
	}
	if after := content(t, "/"+to); after != there {
		t.Error("something stays:", after)
	}
	wantModes(t, "/"+from, modes)
}

func TestTransferToAnotherDiskStops(t *testing.T) {
	from, to := twoDisks(t)
	put(t, "/", from+"/d/a", strings.Repeat("a", 3<<20))
	put(t, "/", from+"/d/b", "b")
	job, err := NewTransfer(TransferOrder{From: "/", To: "/", Into: to, Paths: []string{from + "/d"}, Move: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	setFault(t, func(step string) error {
		if step == "kit publish" {
			cancel()
		}
		return nil
	})
	out, err := job.Run(ctx, nil, func(TransferState) {})
	if err != nil || out.Entries[0].Done || strings.Contains(content(t, "/"+to), ".qcrew") {
		t.Errorf("%+v, %v\n%s", out, err, content(t, "/"+to))
	}
	if get(t, "/", from+"/d/b") != "b" || len(get(t, "/", from+"/d/a")) != 3<<20 {
		t.Error("the originals are touched")
	}
	setFault(t, func(string) error { return nil })
	again(t, job).all(t)
	wantContent(t, "/"+to, "d", "d/a="+strings.Repeat("a", 3<<20), "d/b=b")
	if _, err := os.Lstat("/" + from + "/d"); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the original stays", err)
	}
}
