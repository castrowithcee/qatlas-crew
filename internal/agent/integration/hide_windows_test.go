package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const windowAgent = "windowagent"

// A copy of the test binary plays an agent that is too old where it has a window.
func init() {
	if filepath.Base(os.Args[0]) != windowAgent+".exe" {
		return
	}
	if testutil.HasConsoleWindow() {
		fmt.Println("1.0.0")
	} else {
		fmt.Println("2.0.0")
	}
	os.Exit(0)
}

func TestVersionCheckOpensNoWindow(t *testing.T) {
	if !testutil.WithoutConsole(t) {
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, windowAgent+".exe")
	if err := os.WriteFile(path, program, 0o755); err != nil {
		t.Fatal(err)
	}
	agent := target{id: windowAgent, name: "Fake", minVersion: "2.0.0"}
	if err := agent.checkVersion(Env{GOOS: "windows", Vars: map[string]string{"PATH": dir}}); err != nil {
		t.Fatalf("a window opened: %v", err)
	}
	// The same agent started in the plain way shows that a window would have been noticed.
	if out, err := exec.Command(path).Output(); err != nil || string(out) != "1.0.0\n" {
		t.Fatalf("the plain start said %q, %v, want 1.0.0", out, err)
	}
}
