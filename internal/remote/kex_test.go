package remote

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil/sshserver"
)

func TestParseKeyExchange(t *testing.T) {
	said := func(here, there, took string) string {
		return "debug1: SSH2_MSG_KEXINIT sent\r\ndebug2: local client KEXINIT proposal\r\ndebug2: KEX algorithms: " + here +
			"\r\ndebug2: host key algorithms: ssh-ed25519\r\ndebug2: peer server KEXINIT proposal\r\ndebug2: KEX algorithms: " +
			there + "\r\ndebug1: kex: algorithm: " + took + "\r\nHost key verification failed.\r\n"
	}
	const both = "sntrup761x25519-sha512@openssh.com,curve25519-sha256"
	const old = "curve25519-sha256,kex-strict-c-v00@openssh.com"
	for text, want := range map[string]KeyExchange{
		said(both, both, "sntrup761x25519-sha512@openssh.com"): {"sntrup761x25519-sha512@openssh.com", true, true, true},
		said(old, both, "curve25519-sha256"):                   {"curve25519-sha256", false, false, true},
		said(both, old, "curve25519-sha256"):                   {"curve25519-sha256", false, true, false},
	} {
		if got, err := parseKeyExchange(text); err != nil || got != want {
			t.Errorf("got %+v, %v, want %+v", got, err, want)
		}
	}
	for text, want := range map[string]string{
		said(both, old, "(no match)"):       "in common",
		said(both, both, "evil-method"):     "does not know",
		"ssh: Could not resolve hostname x": "before the key exchange",
	} {
		if got, err := parseKeyExchange(text); err == nil || !strings.Contains(err.Error(), want) ||
			strings.Contains(err.Error(), "evil") {
			t.Errorf("got %+v, %v, want %q", got, err, want)
		}
	}
}

// kexSSH asks the server with an installed ssh and the configuration text. On Windows it is that of Git: the built-in
// one knows no post-quantum method.
func kexSSH(t *testing.T, config string) SSH {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	programs := installed(t)
	return SSH{Target: sshserver.Target, Config: path, Layout: store.Layout{Root: t.TempDir()},
		Program: programs[len(programs)-1], ReadOnly: true}
}

const (
	classicKex = "curve25519-sha256"
	// Every OpenSSH since 8.5 knows the first of these, but that of Windows.
	pinnedKex = "KexAlgorithms sntrup761x25519-sha512@openssh.com,curve25519-sha256"
)

func ask(t *testing.T, s SSH) (KeyExchange, error) {
	t.Helper()
	k, err := s.KeyExchange(context.Background())
	if _, statErr := os.Stat(s.Layout.Run()); statErr == nil && !s.Managed {
		t.Error("asking made the data folder")
	}
	return k, err
}

func TestKeyExchangeWithInstalledSSH(t *testing.T) {
	for name, c := range map[string]struct {
		server []string
		client string
		want   KeyExchange
	}{
		"only the ssh here is too old": {nil, "KexAlgorithms " + classicKex, KeyExchange{classicKex, false, false, true}},
		"only the server is too old":   {[]string{classicKex}, pinnedKex, KeyExchange{classicKex, false, true, false}},
	} {
		server := sshserver.Start(t, sshserver.Options{KeyExchanges: c.server})
		s := kexSSH(t, server.HostBlock(t, sshserver.Target, c.client))
		programs := []string{s.Program}
		if c.client != pinnedKex {
			programs = installed(t)
		}
		for _, s.Program = range programs {
			if got, err := ask(t, s); err != nil || got != c.want {
				t.Errorf("%s, %s: %+v, %v", name, s.Program, got, err)
			}
		}
		if server.Attempts() != 0 || len(server.Commands()) != 0 {
			t.Errorf("%s: %d attempts to log in, commands %v", name, server.Attempts(), server.Commands())
		}
	}
}

// withMLKEM skips where the installed ssh is too old for the only post-quantum method of the test server. The
// recorded output covers those cases everywhere.
func withMLKEM(t *testing.T) string {
	t.Helper()
	const name = "mlkem768x25519-sha256"
	program := kexSSH(t, "").Program
	out, err := exec.Command(program, "-Q", "kex").Output()
	if err != nil || !strings.Contains(string(out), name) {
		t.Skip("the installed ssh does not know " + name)
	}
	return "KexAlgorithms " + name + "," + classicKex
}

func TestKeyExchangePostQuantumAndUnknownHostKey(t *testing.T) {
	client := withMLKEM(t)
	server := sshserver.Start(t, sshserver.Options{})
	// A key the user does not know, and settings that would take and save it.
	known := filepath.Join(t.TempDir(), "known_hosts")
	config := server.HostBlock(t, sshserver.Target, client)
	before, after, _ := strings.Cut(config, "UserKnownHostsFile ")
	_, after, _ = strings.Cut(after, "GlobalKnownHostsFile ")
	_, after, _ = strings.Cut(after, "\n")
	config = before + `UserKnownHostsFile "` + filepath.ToSlash(known) + "\"\n  GlobalKnownHostsFile none\n" +
		"  StrictHostKeyChecking no\n  NoHostAuthenticationForLocalhost yes\n" + after
	got, err := ask(t, kexSSH(t, config))
	if want := (KeyExchange{"mlkem768x25519-sha256", true, true, true}); err != nil || got != want {
		t.Errorf("%+v, %v", got, err)
	}
	if _, err := os.Stat(known); err == nil || server.Attempts() != 0 {
		t.Errorf("a host key was saved, or ssh tried to log in %d times", server.Attempts())
	}
}

// ssh takes a file named with -F whatever its rights are, but not an included one.
func TestKeyExchangeWithConfigOthersMayWrite(t *testing.T) {
	server := sshserver.Start(t, sshserver.Options{})
	s := kexSSH(t, server.HostBlock(t, sshserver.Target, "KexAlgorithms "+classicKex))
	if err := os.Chmod(s.Config, 0o666); err != nil {
		t.Fatal(err)
	}
	if got, err := ask(t, s); err != nil || got.Name != classicKex {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestKeyExchangeUnreachable(t *testing.T) {
	s := kexSSH(t, "Host "+sshserver.Target+"\n  HostName 127.0.0.1\n  Port 1\n")
	if got, err := ask(t, s); err == nil || !strings.Contains(err.Error(), "before the key exchange") {
		t.Errorf("%+v, %v", got, err)
	}
}

// The key exchange of the target counts, and the jump host is passed without a change or a question.
func TestKeyExchangeThroughProxyJump(t *testing.T) {
	jump := sshserver.Start(t, sshserver.Options{})
	target := sshserver.Start(t, sshserver.Options{KeyExchanges: []string{classicKex}})
	to := target.HostBlock(t, sshserver.Target, "ProxyJump jump", pinnedKex)
	// The jump host offers what the target does not.
	s := kexSSH(t, to+jump.HostBlock(t, "jump"))
	got, err := ask(t, s)
	if want := (KeyExchange{classicKex, false, true, false}); err != nil || got != want {
		t.Errorf("%+v, %v", got, err)
	}
	if target.Attempts() != 0 || jump.Attempts() == 0 {
		t.Errorf("attempts: %d at the target, %d at the jump host", target.Attempts(), jump.Attempts())
	}

	// A jump host with an unknown key is not taken, whatever the settings of the user allow.
	known := filepath.Join(t.TempDir(), "known_hosts")
	unknown := strings.ReplaceAll(jump.HostBlock(t, "jump"), "KnownHostsFile ", "KnownHostsFile \""+
		filepath.ToSlash(known)+"\" #")
	s = kexSSH(t, to+strings.Replace(unknown, "Host jump", "Host jump\n  StrictHostKeyChecking accept-new", 1))
	if got, err := ask(t, s); err == nil {
		t.Errorf("through a jump host with an unknown key: %+v", got)
	}
	if _, err := os.Stat(known); err == nil {
		t.Error("the key of the jump host was saved")
	}
}

// An open shared connection is not negotiated anew, so the question takes one of its own and leaves that one be.
func TestKeyExchangeWithOpenSharedConnection(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no shared connection here")
	}
	server := sshserver.Start(t, sshserver.Options{})
	s := kexSSH(t, server.HostBlock(t, sshserver.Target, "KexAlgorithms "+classicKex))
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
	defer cancel()
	control := func(operation string) error {
		args := []string{"-F", s.Config, "-S", s.controlPath(), "-O", operation, s.Target}
		return exec.CommandContext(ctx, s.Program, args...).Run()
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
	attempts, commands := server.Attempts(), server.Commands()
	if got, err := ask(t, s); err != nil || got.Name != classicKex {
		t.Errorf("%+v, %v", got, err)
	}
	if server.Attempts() != attempts || !slices.Equal(server.Commands(), commands) {
		t.Errorf("asking logged in: %d after %d attempts", server.Attempts(), attempts)
	}
	if err := control("check"); err != nil {
		t.Error("the shared connection is gone:", err)
	}
}

// OpenSSH 10.1 and later warns by itself, which must not change what an end of ssh is taken for.
func TestPostQuantumWarningIsNoReason(t *testing.T) {
	const warning = "** WARNING: connection is not using a post-quantum key exchange algorithm.\r\n" +
		"** This session may be vulnerable to \"store now, decrypt later\" attacks.\r\n" +
		"** The server may need to be upgraded. See https://openssh.com/pq.html\r\n"
	for _, f := range failures {
		if classify(f.status, warning+f.stderr, false) != classify(f.status, f.stderr, false) {
			t.Errorf("%q is read differently after the warning", f.stderr)
		}
	}
	if got := classify(exitSSH, warning, false); got != ErrUnreachable {
		t.Errorf("the warning alone: %v", got)
	}
}
