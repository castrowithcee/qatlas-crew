package remote

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestConnect(t *testing.T) {
	s := fake(t, "server")
	ended := filepath.Join(t.TempDir(), "ended")
	t.Setenv(envEnd, ended)
	conn, err := s.Connect(context.Background(), "default")
	if err != nil {
		t.Fatal(err)
	}
	if conn.Agreed().Peer != "fake" {
		t.Errorf("peer = %q", conn.Agreed().Peer)
	}
	if err := conn.Send(&proto.Message{Kind: proto.KindRequest, ID: 7, Method: "x"}); err != nil {
		t.Fatal(err)
	}
	got, err := conn.Recv()
	if err != nil || got.Message.ID != 7 {
		t.Fatal(got, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	// Close has waited for ssh, which saw the end of its input.
	if _, err := os.Stat(ended); err != nil {
		t.Error("ssh did not end by itself:", err)
	}
}

// What the bridge says about an older server is no part of the protocol and may be missing.
func TestConnectHearsOfAnOlderServer(t *testing.T) {
	for mode, want := range map[string][]session.Renewal{
		"server": nil, "renewed-otherwise": nil, "renewed": {{Version: "v1.0.0", Kept: "a command\n[2Jruns"}},
	} {
		s := fake(t, mode)
		var got []session.Renewal
		s.Renewed = func(r session.Renewal) { got = append(got, r) }
		conn, err := s.Connect(context.Background(), "default")
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		_ = conn.Close()
		if !slices.Equal(got, want) {
			t.Errorf("%s: %+v", mode, got)
		}
	}
}

func TestConnectFailures(t *testing.T) {
	for _, tt := range []struct {
		mode string
		kind error
		says string
	}{
		{"auth", ErrAuthRequired, "Permission denied"},
		{"unknown-key", ErrHostKeyUnknown, "ssh -- dev@example.com"},
		{"changed-key", ErrHostKeyChanged, "ssh -- dev@example.com"},
		{"unreachable", ErrUnreachable, "Connection refused"},
		{"newer", ErrOtherVersion, "no common protocol version"},
		{"missing", ErrNotInstalled, "not installed"},
		{"old", ErrNotInstalled, "too old"},
		{"flood", ErrFailed, "too much"},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			conn, err := fake(t, tt.mode).Connect(context.Background(), "default")
			if conn != nil || !errors.Is(err, tt.kind) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("Connect = %v, want %v saying %q", err, tt.kind, tt.says)
			}
			if strings.ContainsAny(err.Error(), "\x1b\r") {
				t.Errorf("control characters in %q", err)
			}
		})
	}
}

func TestConnectGivesUp(t *testing.T) {
	s := fake(t, "hang")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := s.Connect(ctx, "default"); !errors.Is(err, ErrUnreachable) {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %s", took)
	}
}

func TestConnectionBreaksOff(t *testing.T) {
	conn, err := fake(t, "drop").Connect(context.Background(), "default")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Recv(); !errors.Is(err, ErrLost) || !strings.Contains(err.Error(), "closed by remote host") {
		t.Fatal(err)
	}
}

func TestConnectRefusesBadNames(t *testing.T) {
	s := fake(t, "server")
	if _, err := s.Connect(context.Background(), "a; rm x"); err == nil {
		t.Error("a session name reached the shell of the target")
	}
	s.Target = "-oProxyCommand=sh"
	if _, err := s.Connect(context.Background(), "default"); err == nil {
		t.Error("an option passed as target")
	}
}

func TestRun(t *testing.T) {
	s := fake(t, "run")
	var out bytes.Buffer
	in := strings.Repeat("\x00\r\nbytes", 100_000)
	if err := s.run(context.Background(), "cat", strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != in {
		t.Errorf("got %d bytes, want %d", out.Len(), len(in))
	}
	err := s.run(context.Background(), "fail", nil, io.Discard)
	var e *Error
	if !errors.As(err, &e) || e.Kind != ErrFailed || e.Status != 3 {
		t.Fatal(err)
	}
}

func TestAuthenticate(t *testing.T) {
	var said bytes.Buffer
	err := fake(t, "auth").Authenticate(context.Background(), os.Stdin, io.Discard, &said)
	if !errors.Is(err, ErrAuthRequired) || !strings.Contains(said.String(), "Permission denied") {
		t.Fatal(err, said.String())
	}
	if err := fake(t, "run").Authenticate(context.Background(), nil, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestArguments(t *testing.T) {
	short := SSH{Target: "example.com", Layout: store.Layout{Root: "/q"}, Managed: true}
	long := short
	long.Layout.Root = "/" + strings.Repeat("q", 100)
	plainSSH := short
	plainSSH.Managed = false

	background := short.arguments(false, "cmd")
	for _, want := range []string{"BatchMode=yes", "NumberOfPasswordPrompts=0", "StrictHostKeyChecking=yes", "ConnectTimeout=10"} {
		if !slices.Contains(background, want) {
			t.Errorf("background call lacks %s: %v", want, background)
		}
	}
	if got := background[len(background)-4:]; !slices.Equal(got, []string{"-T", "--", "example.com", "cmd"}) {
		t.Errorf("end = %v", got)
	}
	if path := short.controlPath(); path != "" && !slices.Contains(short.arguments(true, "exit"), path) {
		t.Errorf("logging in does not share %s", path)
	}
	if args := long.arguments(false, "cmd"); args[1] != "-S" || args[2] != "none" {
		t.Errorf("too long a path: %v", args)
	}
	for _, apart := range []SSH{short, plainSSH} {
		apart.Apart = true
		if args := strings.Join(apart.arguments(false, "cmd"), " "); !strings.Contains(args, "-S none") || strings.Contains(args, "ControlMaster") {
			t.Errorf("shares a connection: %s", args)
		}
	}
	want := []string{"-o", "StrictHostKeyChecking=yes", "-o", "BatchMode=yes", "-o", "NumberOfPasswordPrompts=0",
		"-T", "--", "example.com", "cmd"}
	if got := plainSSH.arguments(false, "cmd"); !slices.Equal(got, want) {
		t.Errorf("without own options: %v", got)
	}
	want = []string{"-o", "StrictHostKeyChecking=yes", "-T", "--", "example.com", "exit"}
	if got := plainSSH.arguments(true, "exit"); !slices.Equal(got, want) {
		t.Errorf("logging in without own options: %v", got)
	}
}

func TestLoginElsewhere(t *testing.T) {
	s := SSH{Target: "dev@example.com", Layout: store.Layout{Root: t.TempDir()}, Managed: true}
	for newHost, want := range map[bool]string{false: "StrictHostKeyChecking=yes", true: "StrictHostKeyChecking=ask"} {
		command, _, err := s.Login(newHost)
		if err != nil || command[0] != "ssh" || !slices.Contains(command, want) || slices.Contains(command, "BatchMode=yes") {
			t.Errorf("new host %t: %q, %v", newHost, command, err)
		}
		if got := command[len(command)-3:]; !slices.Equal(got, []string{"--", "dev@example.com", "exit"}) {
			t.Errorf("end = %q", got)
		}
		if only := slices.Contains(command, hostKeyOnly); only != (newHost && !s.Shares()) {
			t.Errorf("new host %t: only the host key = %t", newHost, only)
		}
	}
	if s.Managed = false; s.Shares() {
		t.Error("without own options a login would not reach later calls")
	}
	want := []string{"ssh", "-o", "StrictHostKeyChecking=ask", "-o", hostKeyOnly, "-T", "--", "dev@example.com", "exit"}
	if command, _, err := s.Login(true); err != nil || !slices.Equal(command, want) {
		t.Errorf("without own options: %q, %v", command, err)
	}
	if command, _, _ := s.Login(false); slices.Contains(command, hostKeyOnly) {
		t.Errorf("a login ends after the host key: %q", command)
	}
	s.Target = "-oProxyCommand=x"
	if _, _, err := s.Login(true); err == nil {
		t.Error("an option passes as a target")
	}
}

// The cases of the logins are from herdr (src/remote/attach.rs).
func TestClassify(t *testing.T) {
	for _, m := range []string{
		"user@host: Permission denied (publickey).",
		"Permission denied (keyboard-interactive,password).",
		"Permission denied (password).",
		"sign_and_send_pubkey: signing failed for ED25519 from agent: agent refused operation",
	} {
		if got := classify(255, m, false); got != ErrAuthRequired {
			t.Errorf("%q = %v", m, got)
		}
	}
	for _, m := range []string{
		"Host key verification failed.",
		"REMOTE HOST IDENTIFICATION HAS CHANGED!",
		"Permission denied opening /tmp/file",
		"Connection refused",
		"agent disconnected",
		"Permission denied (publickey). Host key verification failed.",
	} {
		if got := classify(255, m, false); got == ErrAuthRequired {
			t.Errorf("%q = %v", m, got)
		}
	}
}
