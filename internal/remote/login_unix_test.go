//go:build unix

package remote

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// held runs script as a held login in a terminal like that of a tab. The script starts a stand-in for what ssh
// starts to reach the target and writes its pid to $0.
func held(t *testing.T, script string) (pty.Terminal, int) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "pid")
	command, err := Held([]string{"/bin/sh", "-c", script, file})
	if err != nil {
		t.Fatal(err)
	}
	term, err := pty.Start(pty.Options{Command: command})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Kill() })
	go func() { _, _ = io.Copy(io.Discard, term) }()
	pid := 0
	testutil.WaitFor(t, 10*time.Second, "the pid of the stand-in", func() bool {
		b, err := os.ReadFile(file)
		if err != nil || !strings.HasSuffix(string(b), "\n") {
			return false
		}
		pid, err = strconv.Atoi(strings.TrimSpace(string(b)))
		return err == nil
	})
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		testutil.WaitFor(t, 10*time.Second, "the stand-in to end", func() bool { return !testutil.Alive(pid) })
	})
	return term, pid
}

func TestHeldLoginLeavesItsProcessesRunning(t *testing.T) {
	term, pid := held(t, `sleep 60 & echo $! > "$0"`)
	res, err := term.Wait()
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("the login ended with %+v, %v", res, err)
	}
	if err := term.Kill(); err != nil { // as the closing of the tab does
		t.Fatal(err)
	}
	if !testutil.Alive(pid) {
		t.Error("what the login started ended with the tab")
	}
}

func TestClosingAHeldLoginEndsEverything(t *testing.T) {
	term, pid := held(t, `sleep 60 & echo $! > "$0"; wait`)
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, 10*time.Second, "the stand-in to end", func() bool { return !testutil.Alive(pid) })
}
