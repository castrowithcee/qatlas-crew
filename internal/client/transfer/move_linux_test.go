package transfer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func modeOf(t *testing.T, p string) os.FileMode {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode()
}

func device(t *testing.T, path string) uint64 {
	t.Helper()
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		t.Skip(err)
	}
	return st.Dev
}

// apart are folders on two real file systems, as paths below "/".
func apart(t *testing.T) (from, to string) {
	t.Helper()
	from = t.TempDir()
	if device(t, from) == device(t, "/dev/shm") {
		t.Skip("only one file system")
	}
	other, err := os.MkdirTemp("/dev/shm", "qcrew-test-")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(other) })
	tree, err := files.Open("/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tree.Close() }()
	aged(t, filepath.Join(from, "x"), "")
	out, err := tree.Move([]string{from[1:] + "/x"}, other[1:], false)
	if err != nil || !errors.Is(out[0].Err, files.ErrApart) {
		t.Fatal(out, err)
	}
	return from[1:], other[1:]
}

var when = time.Unix(1_600_000_000, 0)

func aged(t *testing.T, p, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o700), os.WriteFile(p, []byte(text), 0o700), os.Chmod(p, 0o770),
		os.Chtimes(p, when, when)); err != nil {
		t.Fatal(err)
	}
}

// What a rename refuses arrives with its rights and times, and the originals are gone.
func TestMoveBetweenFileSystems(t *testing.T) {
	from, to := apart(t)
	content := map[string]string{"d/large": strings.Repeat("0123456789abcdef", 1<<20), "d/empty": "", "d/sub/run": "#!/bin/sh"}
	for name, text := range content {
		aged(t, filepath.Join("/", from, name), text)
	}
	const shared = os.ModeSetgid | 0o770
	if err := errors.Join(os.Symlink("sub/run", filepath.Join("/", from, "d/link")), os.Chmod(filepath.Join("/", from, "d/sub"), shared)); err != nil {
		t.Fatal(err)
	}
	m := New()
	defer m.Close()
	open := func(context.Context) (Side, error) { return Local(), nil }
	m.Start(Order{From: Place{Machine: "a", At: api.FilesAt{Root: "/"}, Open: open},
		To: Place{Machine: "a", At: api.FilesAt{Root: "/", Path: to}, Open: open}, Paths: []string{from + "/d"}, Move: true})
	testutil.WaitFor(t, 20*time.Second, "the move to end", func() bool { return m.Jobs()[0].State.Over() })
	if j := m.Jobs()[0]; j.State != Done || j.Trouble != 0 || len(j.Moved) != 1 {
		t.Fatalf("%+v", j)
	}
	if _, err := os.Lstat(filepath.Join("/", from, "d")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the original is there:", err)
	}
	for name, text := range content {
		p := filepath.Join("/", to, name)
		b, _ := os.ReadFile(p)
		if info, err := os.Stat(p); err != nil || string(b) != text || info.Mode() != 0o770 || !info.ModTime().Equal(when) {
			t.Errorf("%s: %d bytes, %v, %v", name, len(b), info, err)
		}
	}
	if l, err := os.Readlink(filepath.Join("/", to, "d/link")); err != nil || l != "sub/run" {
		t.Errorf("link to %q, %v", l, err)
	}
	if got := modeOf(t, filepath.Join("/", to, "d/sub")); got != os.ModeDir|shared {
		t.Error(got)
	}
}
