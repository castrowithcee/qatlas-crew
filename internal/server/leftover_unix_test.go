//go:build linux || darwin

package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// leftoverLaunch runs the test program in a terminal that stays.
func leftoverLaunch() api.Launch {
	return api.Launch{
		Command: []string{"/bin/sh", "-c", `"$HELPER" -test.run='^TestLeftoverProgram$'; exec sleep 300`},
		Env:     []string{"HELPER=" + os.Args[0], envLeftover + "=launch"},
	}
}

// startRoles starts processes that look like the server and the holder.
func startRoles(t *testing.T, session, pane string) {
	t.Helper()
	startRole(t, "server", session, pane)
	startRole(t, "holder", session, pane)
}

// startRole starts a process that looks like the server or holder of the session
// in the environment of a pane. It waits until the test ends.
func startRole(t *testing.T, role, session, pane string) {
	t.Helper()
	cmd := exec.Command("/bin/sh")
	cmd.Args, cmd.Dir = []string{os.Args[0], role, session}, t.TempDir()
	cmd.Env = append(os.Environ(), "QCREW_SESSION="+session, "QCREW_PANE_ID="+pane)
	if err := os.WriteFile(filepath.Join(cmd.Dir, role), []byte("read x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
}
