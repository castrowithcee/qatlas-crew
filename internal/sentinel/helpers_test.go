package sentinel

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const fakeNode = "QCREW_TEST_FAKE_NODE"

// A copy of the test binary named node plays one that fails. A file beside it names the mode, else the
// environment does.
func TestMain(m *testing.M) {
	mode := os.Getenv(fakeNode)
	if b, err := os.ReadFile(os.Args[0] + ".mode"); err == nil {
		mode = string(b)
	}
	if mode == "" || !strings.HasPrefix(filepath.Base(os.Args[0]), "node") {
		os.Exit(m.Run())
	}
	playNode(mode)
	os.Exit(0)
}

// playNode behaves as a Node of this mode does.
func playNode(mode string) {
	switch mode {
	case "current":
		fmt.Println("v22.0.0")
	case "old":
		if os.Args[1] == "--version" {
			fmt.Println("v18.19.0")
			os.Exit(0)
		}
		fmt.Fprint(os.Stderr, "v18.19.0")
		os.Exit(exitTooOld)
	case "crash":
		fmt.Fprintln(os.Stderr, "boom")
		os.Exit(1)
	case "garbage":
		fmt.Println("hello")
	case "allow":
		fmt.Println(`{"hookSpecificOutput":{"permissionDecision":"allow"}}`)
	case "ask":
		fmt.Println(`{"hookSpecificOutput":{"permissionDecision":"ask"}}`)
	case "deny-exit":
		fmt.Println(`{"hookSpecificOutput":{"permissionDecision":"deny"}}`)
		os.Exit(2)
	case "silent-exit":
		os.Exit(2)
	case "error":
		fmt.Fprintln(os.Stderr, "CC Safety Net error: boom")
	case "hang":
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), fakeNode+"=sleep")
		child.Stdout = os.Stdout
		if err := child.Start(); err != nil {
			os.Exit(1)
		}
		_ = os.WriteFile(os.Getenv(fakeNode+"_PID"), []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		time.Sleep(time.Minute)
	case "sleep":
		time.Sleep(time.Minute)
	}
}

// useFakeNode leaves only a fake node of this mode in PATH.
func useFakeNode(t *testing.T, mode string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	name := "node"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), program, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv(fakeNode, mode)
}

// needNode skips a test that runs the real check where there is no Node for it.
func needNode(t *testing.T) string {
	t.Helper()
	n := FindNode(t.Context(), store.Layout{Root: t.TempDir()})
	if n.Err != nil {
		t.Skip(n.Err)
	}
	return n.Path
}
