//go:build linux || darwin

package proto

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// testAddr returns a socket path that is unique and short: the system limit
// is about 100 bytes, which a macOS temp directory can exceed.
func testAddr(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "qp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

// other is a user id that is not ours. No process needs to run as it: the
// check compares the peer's id with the id the listener or dialer expects.
func other() uint32 { return uint32(os.Getuid()) + 1 }

func listenAs(addr string, foreign bool) (Listener, error) {
	if foreign {
		return listenUnix(addr, other())
	}
	return Listen(addr)
}

func dialAs(addr string, foreign bool) (io.ReadWriteCloser, error) {
	if foreign {
		return dialUnix(addr, other())
	}
	return Dial(addr)
}

func TestSocketIsPrivate(t *testing.T) {
	addr := testAddr(t)
	l, err := Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if fi, err := os.Stat(addr); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("socket mode: %v %v", fi, err)
	}
	if _, err := Listen(addr); err == nil {
		t.Error("a second listener took over a live socket")
	}
}

func TestStaleSocketIsReplaced(t *testing.T) {
	addr := testAddr(t)
	l, err := Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	l.(*unixListener).l.SetUnlinkOnClose(false)
	l.Close() // leaves the file behind
	l2, err := Listen(addr)
	if err != nil {
		t.Fatalf("stale socket: %v", err)
	}
	l2.Close()
	if err := os.WriteFile(addr, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(addr); err == nil {
		t.Error("replaced a regular file")
	}
}
