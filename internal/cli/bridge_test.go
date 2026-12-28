package cli

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// envBridge lets the test program stand in for ssh, as if the target were this
// machine: it runs the bridge that the command line names.
const envBridge = "QCREW_TEST_SSH_BRIDGE"

// It runs before TestMain, whose arguments are not those of ssh. The server that
// the bridge starts inherits envBridge and has other arguments.
func init() {
	if os.Getenv(envBridge) == "" || len(os.Args) < 2 || os.Args[1] != "-o" {
		return
	}
	takeVersion()
	_, args, _ := strings.Cut(strings.TrimRight(os.Args[len(os.Args)-1], "'"), remote.BridgeCommand)
	os.Exit(RunBridge(strings.Fields(args), os.Stdin, os.Stdout, os.Stderr))
}

func TestBridgeKeepsTheSessionRunning(t *testing.T) {
	root := shortDir(t)
	t.Setenv(store.EnvHome, root)
	t.Setenv(envBridge, "1")
	s, err := session.Open(store.Layout{Root: root}, "far")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Stop(); err != nil {
			t.Log(err)
		}
	})
	target := remote.SSH{Target: "example.com", Layout: store.Layout{Root: root}, Program: os.Args[0]}

	conn, err := target.Connect(context.Background(), "far")
	if err != nil {
		t.Fatal(err)
	}
	launch := api.Launch{Command: []string{os.Args[0], "test-echo"}}
	if err := call(conn, api.MethodSpaceCreate, api.SpaceCreate{Name: "kept", Launch: launch}, nil); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil && err != io.EOF {
		t.Fatal(err)
	}

	again, err := s.Connect()
	if err != nil {
		t.Fatal("the server ended with the connection:", err)
	}
	_ = again.Close()
}
