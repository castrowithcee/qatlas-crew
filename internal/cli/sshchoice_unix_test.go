//go:build unix

package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// chosenSSH makes a fake ssh in a folder with a space the chosen one. The ssh in PATH fails and leaves a mark.
func chosenSSH(t *testing.T, here store.Layout) (calls func() int, wrong string) {
	t.Helper()
	far := os.Getenv("FAR")
	chosen := filepath.Join(t.TempDir(), "open ssh", "ssh")
	if err := os.MkdirAll(filepath.Dir(chosen), 0o700); err != nil {
		t.Fatal(err)
	}
	mark := strings.Replace(fakeSSH, "#!/bin/sh\n", "#!/bin/sh\necho >> \"$FAR/chosen\"\n", 1)
	wrong = filepath.Join(far, "wrong")
	for path, script := range map[string]string{
		chosen: mark, filepath.Join(os.Getenv("FAKE_BIN"), "ssh"): "#!/bin/sh\necho >> \"$FAR/wrong\"\nexit 255\n",
	} {
		if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	setSSH(t, here, chosen)
	return func() int {
		b, _ := os.ReadFile(filepath.Join(far, "chosen"))
		return len(b)
	}, wrong
}

func setSSH(t *testing.T, l store.Layout, program string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(l.ConfigFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.ConfigFile(), []byte("format: 1\nssh_program: '"+program+"'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Every way to another machine starts the chosen ssh.
func TestChosenSSHForEveryConnection(t *testing.T) {
	here, _ := otherMachine(t)
	calls, wrong := chosenSSH(t, here)
	f := &far{ssh: sshTo(here, "dev@example.com", ""), session: session.Default}
	seen := 0
	for _, way := range waysThere(t, here, f) {
		if err := way.use(); err != nil {
			t.Fatal(way.name, err)
		}
		if now := calls(); now == seen {
			t.Errorf("%s did not start the chosen ssh", way.name)
		} else {
			seen = now
		}
	}
	if _, err := os.Stat(wrong); err == nil {
		t.Error("the ssh in PATH was started")
	}

	// A change holds for the next connection of a --remote run too, and a missing program is not replaced.
	setSSH(t, here, "/nowhere/ssh")
	if _, err := f.connect(io.Discard); err == nil || !strings.Contains(err.Error(), "setting ssh_program") {
		t.Errorf("--remote after the change: %v", err)
	}
	says(t, machine(t, 1, "status"), "setting ssh_program", "/nowhere/ssh")
	if _, err := os.Stat(wrong); err == nil {
		t.Error("the ssh in PATH was started instead of the missing one")
	}
}

type wayThere struct {
	name string
	use  func() error
}

// waysThere are the ways to another machine, in the order they work in.
func waysThere(t *testing.T, here store.Layout, f *far) []wayThere {
	t.Helper()
	s, err := session.Open(here, session.Default)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	one := remote.Machine{ID: "x", Name: "example.com", Target: "dev@example.com", Session: session.Default}
	closed := func(conn *proto.Conn, err error) error {
		if err == nil {
			_ = conn.Close()
		}
		return err
	}
	command := func(args ...string) func() error {
		return func() error { machine(t, 0, args...); return nil }
	}
	return []wayThere{
		{"setting up and adding", command("add", "dev@example.com")},
		{"reconnect", command("reconnect", "example.com")},
		{"--machine", func() error { ctl(t, "", 0, "--machine", "example.com", "space", "list"); return nil }},
		{"connecting", func() error {
			return closed(dialer(s, here, &ui.Sidebar{Setup: &ui.Setup{}, Renewals: &ui.Renewals{}})(ctx, one, false))
		}},
		{"copying files", func() error { return closed(extraDialer(s, here)(ctx, one, false)) }},
		{"--remote", func() error { return closed(f.connect(io.Discard)) }},
		{"copying files with --remote", func() error { return closed(f.extra(ctx)) }},
	}
}
