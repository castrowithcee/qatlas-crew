package remote

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil/sshserver"
)

// unknownTo makes a block of HostBlock save host keys in known, which holds none, and adds lines before all others.
func unknownTo(block, known string, lines ...string) string {
	host, rest, _ := strings.Cut(block, "\n")
	rest = strings.ReplaceAll(rest, "KnownHostsFile ", "KnownHostsFile \""+filepath.ToSlash(known)+"\" #")
	return host + "\n  " + strings.Join(append(lines, ""), "\n  ") + rest
}

// look has the target detected as doctor does and checks that nothing is left behind.
func look(t *testing.T, s SSH) error {
	t.Helper()
	temp := filepath.Join(t.TempDir(), "a 'b") // ssh hands the path to a shell
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, temp)
	}
	_, err := s.Detect(context.Background())
	if left, readErr := os.ReadDir(temp); readErr != nil || len(left) != 0 {
		t.Errorf("left in the temporary folder: %v, %v", left, readErr)
	}
	return err
}

// The test server answers no question about qcrew, so that what it was asked tells whether ssh came through.
func TestReadOnlyThroughProxyJump(t *testing.T) {
	for _, program := range installed(t) {
		jump, target := sshserver.Start(t, sshserver.Options{}), sshserver.Start(t, sshserver.Options{})
		to := target.HostBlock(t, sshserver.Target, "ProxyJump jump")

		for _, policy := range []string{"accept-new", "no"} {
			known := filepath.Join(t.TempDir(), "known_hosts")
			s := kexSSH(t, to+unknownTo(jump.HostBlock(t, "jump"), known, "StrictHostKeyChecking "+policy,
				"ControlMaster auto", "ControlPersist 60"))
			s.Program = program
			if err := look(t, s); !errors.Is(err, ErrHostKeyUnknown) {
				t.Errorf("%s, %s: %v", program, policy, err)
			}
			if _, err := os.Stat(known); err == nil {
				t.Errorf("%s, %s: the key of the jump host was saved", program, policy)
			}
			if jump.Attempts() != 0 || target.Attempts() != 0 {
				t.Errorf("%s, %s: ssh tried to log in", program, policy)
			}
		}

		s := kexSSH(t, to+jump.HostBlock(t, "jump"))
		s.Program = program
		if err := look(t, s); errors.Is(err, ErrHostKeyUnknown) || len(target.Commands()) == 0 {
			t.Errorf("%s, known jump host: %v", program, err)
		}
	}
}

func TestReadOnlyWithoutJumpHost(t *testing.T) {
	for _, program := range installed(t) {
		server := sshserver.Start(t, sshserver.Options{})
		s := kexSSH(t, server.HostBlock(t, sshserver.Target))
		s.Program = program
		if err := os.Chmod(s.Config, 0o666); err != nil { // ssh takes a file named with -F all the same
			t.Fatal(err)
		}
		if err := look(t, s); len(server.Commands()) == 0 {
			t.Errorf("%s: %v", program, err)
		}
		known := filepath.Join(t.TempDir(), "known_hosts")
		s = kexSSH(t, unknownTo(server.HostBlock(t, sshserver.Target), known, "StrictHostKeyChecking no"))
		s.Program = program
		if err := look(t, s); !errors.Is(err, ErrHostKeyUnknown) {
			t.Errorf("%s, unknown host key: %v", program, err)
		}
		if _, err := os.Stat(known); err == nil {
			t.Errorf("%s: the host key was saved", program)
		}
	}
}

// openShared opens the shared connection of s, which control then asks about.
func openShared(t *testing.T, s *SSH) (control func(operation string) error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("no shared connection here")
	}
	root, err := os.MkdirTemp("", "q") // short enough for a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	s.Layout, s.Managed, s.ReadOnly = store.Layout{Root: root}, true, false
	if !s.Shares() {
		t.Skip("the temporary folder is too deep for a socket")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	control = func(operation string) error {
		return exec.CommandContext(ctx, s.Program, "-F", s.Config, "-S", s.controlPath(), "-O", operation, s.Target).Run()
	}
	cmd, err := s.command(ctx, false, "hello")
	if err != nil {
		t.Fatal(err)
	}
	background(cmd)
	if err := cmd.Run(); err != nil && control("check") != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = control("exit") })
	return control
}

// An open shared connection serves what doctor asks and stays open.
func TestReadOnlyUsesOpenSharedConnection(t *testing.T) {
	server := sshserver.Start(t, sshserver.Options{})
	s := kexSSH(t, server.HostBlock(t, sshserver.Target))
	control := openShared(t, &s)
	attempts, commands := server.Attempts(), len(server.Commands())
	s.Managed, s.ReadOnly = false, true
	err := look(t, s)
	if server.Attempts() != attempts || len(server.Commands()) == commands {
		t.Errorf("%d attempts to log in after %d, %d commands after %d: %v", server.Attempts(), attempts,
			len(server.Commands()), commands, err)
	}
	if err := control("check"); err != nil {
		t.Error("the shared connection is gone:", err)
	}
}
