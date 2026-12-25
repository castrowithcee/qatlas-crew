//go:build !windows

package files

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"
)

// service is a real SFTP service with the rights of this process.
func service(t *testing.T) (*Elevated, net.Conn) {
	t.Helper()
	here, there := net.Pipe()
	server, err := sftp.NewServer(there)
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { defer close(ended); _ = server.Serve() }()
	e, err := NewElevated(here)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { here.Close(); e.Wait(); <-ended })
	return e, here
}

// served returns a folder with a.txt of mode 0640, setgid, and a link to it.
func served(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "sub", "a.txt")
	if err := errors.Join(
		os.Mkdir(filepath.Dir(file), 0o755), os.WriteFile(file, []byte("old\r\n"), 0o600),
		os.Chmod(file, 0o640|os.ModeSetuid), os.Symlink("sub/a.txt", filepath.Join(dir, "link")),
		os.Symlink("..", filepath.Join(dir, "out")), os.Symlink("/etc", filepath.Join(dir, "etc")),
	); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestElevatedSaves(t *testing.T) {
	e, _ := service(t)
	dir := served(t)
	file := filepath.Join(dir, "sub", "a.txt")
	c, err := e.Read(dir, "link")
	if err != nil || c.Text != "old\r\n" || c.EOL != EOLCRLF || c.Owner != "" {
		t.Fatalf("%+v, %v", c, err)
	}
	edit := Edit{Text: "new\n", Encoding: c.Encoding, EOL: c.EOL, Revision: c.Revision}
	saved, err := e.Save(dir, "link", edit)
	if err != nil || saved.Changed {
		t.Fatalf("%+v, %v", saved, err)
	}
	if b, _ := os.ReadFile(file); string(b) != "new\r\n" || saved.Revision != hashOf(b) {
		t.Errorf("%q", b)
	}
	if info, err := os.Lstat(file); err != nil || info.Mode() != 0o640|os.ModeSetuid {
		t.Error(info.Mode(), err)
	}
	if to, _ := os.Readlink(filepath.Join(dir, "link")); to != "sub/a.txt" {
		t.Error("the link was replaced")
	}
	if got := names(t, filepath.Dir(file)); len(got) != 1 {
		t.Errorf("left behind: %v", got)
	}
}

func TestElevatedRefuses(t *testing.T) {
	e, _ := service(t)
	dir := served(t)
	file := filepath.Join(dir, "sub", "a.txt")
	for _, rel := range []string{"out/x", "etc/hosts", "../x", "/etc/hosts"} {
		if _, err := e.Read(dir, rel); !errors.Is(err, ErrOutside) {
			t.Errorf("%s: %v", rel, err)
		}
	}
	if err := unix.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"pipe", "sub"} {
		if _, err := e.Read(dir, rel); !errors.Is(err, ErrKind) {
			t.Errorf("%s: %v", rel, err)
		}
	}
	c, err := e.Read(dir, "link")
	if err != nil {
		t.Fatal(err)
	}
	edit := Edit{Text: "new\n", Encoding: c.Encoding, EOL: c.EOL, Revision: c.Revision}
	refused := func(want error) {
		t.Helper()
		if _, err := e.Save(dir, "link", edit); !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
		if b, _ := os.ReadFile(file); string(b) != "old\r\n" {
			t.Errorf("%q was written", b)
		}
	}
	if err := os.Link(file, filepath.Join(dir, "second")); err != nil {
		t.Fatal(err)
	}
	refused(ErrHardLinked)
	_ = os.Remove(filepath.Join(dir, "second"))
	_ = os.Chmod(file, 0o440)
	refused(ErrReadOnly)
}

func TestElevatedNoticesAChangeWhileSaving(t *testing.T) {
	e, _ := service(t)
	dir := served(t)
	file := filepath.Join(dir, "sub", "a.txt")
	c, err := e.Read(dir, "sub/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	setFault(t, func(step string) error {
		if step == "check" {
			return os.WriteFile(file, []byte("other"), 0o600)
		}
		return nil
	})
	edit := Edit{Text: "new", Encoding: c.Encoding, Revision: c.Revision}
	for range 2 { // the second time it is seen at once
		saved, err := e.Save(dir, "sub/a.txt", edit)
		if err != nil || !saved.Changed || saved.Revision != hashOf([]byte("other")) {
			t.Errorf("%+v, %v", saved, err)
		}
	}
	if got := names(t, filepath.Dir(file)); len(got) != 1 {
		t.Errorf("left behind: %v", got)
	}
}

func TestElevatedAfterItsEnd(t *testing.T) {
	e, stream := service(t)
	dir := served(t)
	stream.Close()
	e.Wait()
	if _, err := e.Read(dir, "link"); !errors.Is(err, ErrEnded) {
		t.Errorf("got %v", err)
	}
	if _, err := e.Save(dir, "link", Edit{Encoding: "utf-8"}); !errors.Is(err, ErrEnded) {
		t.Errorf("got %v", err)
	}
	broken, other := net.Pipe()
	go func() { _, _ = io.CopyN(io.Discard, other, 5); other.Close() }()
	if _, err := NewElevated(broken); err == nil {
		t.Error("a service without an answer was taken")
	}
}

func TestForeignOwner(t *testing.T) {
	info, err := os.Stat("/")
	if err != nil || os.Geteuid() == 0 {
		t.Skip("no file of another user")
	}
	tree, err := Open("/")
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	entries, _, err := tree.List("")
	if err != nil {
		t.Fatal(err)
	}
	if want := foreignOwner(info); want == "" || len(entries) == 0 || entries[0].Owner == "" {
		t.Errorf("owner %q, entries %+v", want, entries)
	}
	mine := served(t)
	own, err := Open(mine)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	if entries, _, err := own.List(""); err != nil || entries[0].Owner != "" {
		t.Errorf("%+v, %v", entries, err)
	}
}
