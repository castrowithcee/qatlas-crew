//go:build !windows

package store

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// shortTemp has paths that leave room for sockets, also on macOS.
func shortTemp(t *testing.T) Temp {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "qt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return Temp{Dir: Layout{Root: root}.Tmp(), Session: "one"}
}

func TestTempStaysWhileASocketIsServed(t *testing.T) {
	for _, network := range []string{"unix", "unixgram"} {
		one := shortTemp(t)
		dir := create(t, one, "pn_1")
		sub := filepath.Join(dir, "ssh")
		if err := os.Mkdir(sub, 0o700); err != nil {
			t.Fatal(err)
		}
		address := &net.UnixAddr{Name: filepath.Join(sub, "s"), Net: network}
		var stop func() error
		if network == "unix" {
			l, err := net.ListenUnix(network, address)
			if err != nil {
				t.Fatal(err)
			}
			l.SetUnlinkOnClose(false)
			stop = l.Close
		} else {
			c, err := net.ListenUnixgram(network, address)
			if err != nil {
				t.Fatal(err)
			}
			stop = c.Close
		}
		if err := one.Remove("pn_1"); !errors.Is(err, ErrTempInUse) || !exists(address.Name) {
			t.Fatalf("%s served: %v", network, err)
		}
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if !exists(address.Name) {
			t.Fatalf("%s: no socket is left to look at", network)
		}
		if err := one.Remove("pn_1"); err != nil || exists(dir) {
			t.Errorf("%s left behind: %v", network, err)
		}
	}
}

func TestTempRemovesWhatIsReadOnly(t *testing.T) {
	one := shortTemp(t)
	dir := create(t, one, "pn_1")
	outside, file := precious(t)
	if err := os.Chmod(outside, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(outside, 0o700) })
	cache := filepath.Join(dir, "mod", "cache")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "go.mod"), nil, 0o400); err != nil {
		t.Fatal(err)
	}
	link(t, outside, filepath.Join(cache, "out"))
	link(t, file, filepath.Join(cache, "file"))
	for _, d := range []string{cache, filepath.Dir(cache), dir} {
		if err := os.Chmod(d, 0o500); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Dir(cache), 0); err != nil {
		t.Fatal(err)
	}
	if err := one.Remove("pn_1"); err != nil || exists(dir) {
		t.Errorf("left behind: %v", err)
	}
	info, err := os.Stat(outside)
	if err != nil || info.Mode().Perm() != 0o500 || !exists(file) {
		t.Errorf("the target of the link was touched: %v, %v", info, err)
	}
}
