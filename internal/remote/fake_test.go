package remote

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// The test program stands in for ssh when envFake names what it is to do.
const (
	envFake = "QCREW_TEST_SSH"
	envEnd  = "QCREW_TEST_SSH_END" // a file written when the fake ends by itself
)

func TestMain(m *testing.M) {
	if mode := os.Getenv(envFake); mode != "" {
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
	"missing":     {127, "/bin/sh: 1: exec: qcrew: not found"},
	"old":         {2, `qcrew: unknown command "remote-bridge"`},
}

func fakeSSH(mode, command string) int {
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
	conn, err := proto.ServerHandshake(rw, proto.Hello{
		Version: proto.Version, MinVersion: proto.MinVersion, Program: "fake",
	})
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
