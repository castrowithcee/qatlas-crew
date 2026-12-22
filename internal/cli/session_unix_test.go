//go:build unix

package cli

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func alive(pid int) bool { return syscall.Kill(pid, 0) != syscall.ESRCH }

func TestSignals(t *testing.T) {
	l, tr := newHome(t), track(t)
	inherited, ours, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer inherited.Close()
	c := startClient(t, "signals", tr, func(cmd *exec.Cmd) { cmd.ExtraFiles = []*os.File{ours} })
	ours.Close()
	c.release()
	c.waitReady()
	pid := serverPID(t, l, "signals")
	if sid, err := unix.Getsid(pid); err != nil || sid != pid {
		t.Errorf("the server is in session %d, %v", sid, err)
	}

	c.kill()
	// The client had this descriptor from its parent. The server must not.
	if err := inherited.SetReadDeadline(time.Now().Add(deadline)); err != nil {
		t.Fatal(err)
	}
	if _, err := inherited.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
		t.Errorf("the server holds a descriptor of the client: %v", err)
	}

	if err := syscall.Kill(pid, syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	tr.waitBeats(t)
	connect(t, l, "signals")
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitGone(t, pid)
	tr.waitLive(t, 0)
	checkLog(t, l, "signals")
	if got := qcrew(t, 0, "list"); !strings.Contains(got, "stopped") {
		t.Error(got)
	}
}

func TestCrashIsLogged(t *testing.T) {
	l := newHome(t)
	startSession(t, l, "default")
	pid := serverPID(t, l, "default")
	if err := syscall.Kill(pid, syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	waitGone(t, pid)
	if log := readLog(t, l, "default"); !strings.Contains(log, "goroutine ") {
		t.Errorf("the log lacks the crash:\n%s", log)
	}
}
