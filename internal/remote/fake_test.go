package remote

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// The test program stands in for ssh when envFake names what it is to do.
const (
	envFake = "QCREW_TEST_SSH"
	envEnd  = "QCREW_TEST_SSH_END"  // a file written when the fake ends by itself
	envSeen = "QCREW_TEST_SSH_SEEN" // a file that gets a line for each command: posix or windows
	// envShell is the only kind of command that the target understands, both if empty.
	envShell = "QCREW_TEST_SSH_SHELL"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == LoginCommand {
		os.Exit(RunLogin(os.Args[2:], os.Stderr))
	}
	if mode := os.Getenv(envFake); mode != "" {
		// "proxy:mode" is mode behind a proxy, whose words only a connection that is not shared shows.
		if behind, ok := strings.CutPrefix(mode, "proxy:"); ok {
			if mode = "hidden"; slices.Contains(os.Args, "none") {
				mode = behind
			}
		}
		os.Exit(fakeSSH(mode, os.Args[len(os.Args)-1]))
	}
	os.Exit(m.Run())
}

// failures are what ssh and a login shell say, with their exit status.
var failures = map[string]struct {
	status int
	stderr string
}{
	"auth":        {255, "dev@example.com: Permission denied (publickey)."},
	"unknown-key": {255, "No ED25519 host key is known for example.com and you have requested strict checking.\r\nHost key verification failed."},
	"changed-key": {255, "@ WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED! @\r\n\x1b[31mHost key verification failed."},
	"unreachable": {255, "ssh: connect to host example.com port 22: Connection refused"},
	"hidden":      {255, "Connection closed by UNKNOWN port 65535\r"},
	"missing":     {127, "/bin/sh: 1: exec: qcrew: not found"},
	"old":         {2, `qcrew: unknown command "remote-bridge"`},
	// PowerShell as the shell of the SSH service makes every status 1.
	"windows-missing": {1, "qcrew was not found\n" + statusMarker + "127"},
	"windows-old":     {1, `qcrew: unknown command "remote-bridge"` + "\n" + statusMarker + "2"},
}

func fakeSSH(mode, command string) int {
	kind := "posix"
	if strings.HasPrefix(command, "powershell.exe ") {
		kind = "windows"
	}
	if seen := os.Getenv(envSeen); seen != "" {
		f, err := os.OpenFile(seen, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return 1
		}
		fmt.Fprintln(f, kind)
		_ = f.Close()
	}
	switch shell := os.Getenv(envShell); {
	case shell == "" || shell == kind:
	case kind == "posix":
		fmt.Fprintln(os.Stderr, "Das System kann den angegebenen Pfad nicht finden.")
		return 1
	default:
		fmt.Fprintln(os.Stderr, "sh: 1: powershell.exe: not found")
		return exitNotFound
	}
	if f, ok := failures[mode]; ok {
		fmt.Fprintln(os.Stderr, f.stderr)
		return f.status
	}
	switch mode {
	case "hang":
		time.Sleep(time.Minute)
		return 1
	case "flood":
		for range maxPreamble/64 + 1 {
			fmt.Println(strings.Repeat("x", 63))
		}
		time.Sleep(time.Minute)
		return 1
	}
	// A login shell that talks before the command runs.
	fmt.Printf("Welcome to example.com\n\x1b[2J%s not quite\nno newline at the end", readyMarker)
	switch mode {
	case "renewed":
		_ = tellRenewal(os.Stdout, session.Renewal{Version: "v1.0.0", Kept: "a command\n\x1b[2Jruns"})
	case "renewed-otherwise": // by a version that tells it in another form
		fmt.Printf("\n%s[1]\n", renewalLine)
	}
	fmt.Printf("\n%s\r\n", readyMarker)
	switch mode {
	case "run":
		_, _ = io.Copy(os.Stdout, os.Stdin)
		if strings.Contains(command, "fail") {
			fmt.Fprintln(os.Stderr, "Permission denied (publickey)") // of the command, not of ssh
			return 3
		}
		return 0
	default:
		return fakeServer(mode)
	}
}

// fakeServer greets and then sends back every message.
func fakeServer(mode string) int {
	in := bufio.NewReader(os.Stdin)
	rw := struct {
		io.Reader
		io.Writer
		io.Closer
	}{in, os.Stdout, os.Stdin}
	hello := proto.Hello{Version: proto.Version, MinVersion: proto.MinVersion, Program: "fake"}
	if mode == "newer" {
		hello.Version, hello.MinVersion = proto.Version+1, proto.Version+1
	}
	conn, err := proto.ServerHandshake(rw, hello)
	if err != nil {
		return 1
	}
	if mode == "drop" {
		fmt.Fprintln(os.Stderr, "Connection to example.com closed by remote host.")
		return 255
	}
	for {
		got, err := conn.Recv()
		if err != nil {
			break
		}
		if err := conn.Send(got.Message); err != nil {
			return 1
		}
	}
	if path := os.Getenv(envEnd); path != "" {
		_ = os.WriteFile(path, nil, 0o600)
	}
	return 0
}

// fake returns a target whose ssh behaves as mode says.
func fake(t *testing.T, mode string) SSH {
	t.Helper()
	t.Setenv(envFake, mode)
	// The data directory is short so that a socket in it has a valid path.
	return SSH{Target: "dev@example.com", Layout: store.Layout{Root: t.TempDir()}, Program: os.Args[0]}
}
