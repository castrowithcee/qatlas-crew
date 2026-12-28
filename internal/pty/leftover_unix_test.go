//go:build linux || darwin

package pty

import (
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

var detachedLine = regexp.MustCompile(`detached=(\d+)\.`)

// startDetaching runs a terminal of the session that keeps one job and has one
// process detach, and returns the pid of the latter. It is killed at the end.
func startDetaching(t *testing.T, session, pane string) (Terminal, int) {
	t.Helper()
	term, out, _ := start(t, envHelper+`=launch "$HELPER" -test.run='^TestLeftoverHelper$'; sleep 300; echo`,
		"HELPER="+os.Args[0], "QCREW_SESSION="+session, "QCREW_PANE_ID="+pane)
	testutil.WaitFor(t, wait, "the detached process", func() bool { return detachedLine.MatchString(out.String()) })
	pid, err := strconv.Atoi(detachedLine.FindStringSubmatch(out.String())[1])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		testutil.WaitFor(t, wait, "the detached process gone", func() bool { return !alive(pid) })
	})
	return term, pid
}

func leftoverPIDs(t *testing.T, session string, open ...string) []int {
	t.Helper()
	panes := map[string][]ProcessID{}
	for _, p := range open {
		panes[p] = nil
	}
	found, err := Leftovers(session, panes)
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, p := range found {
		pids = append(pids, p.ID.PID)
	}
	return pids
}

func TestLeftovers(t *testing.T) {
	session := "leftovers-" + strconv.Itoa(os.Getpid())
	term, pid := startDetaching(t, session, "p1")
	_, foreign := startDetaching(t, session+"-other", "p1")

	// A command of the program itself in the environment of the pane.
	own := exec.Command("/bin/sleep", "300")
	own.Args[0] = os.Args[0]
	own.Env = append(os.Environ(), "QCREW_SESSION="+session, "QCREW_PANE_ID=p1")
	detach(own)
	if err := own.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = own.Process.Kill(); _ = own.Wait() })

	// Open: only what detached, not the shell and its job.
	found, err := Leftovers(session, map[string][]ProcessID{"p1": nil})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].ID.PID != pid {
		t.Fatalf("open terminal: %+v, want pid %d", found, pid)
	}
	p := found[0]
	if p.Pane != "p1" || p.Closed || p.Group != pid || p.Name != "detached-helper" || p.Memory == 0 || p.Started.IsZero() {
		t.Errorf("unexpected %+v", p)
	}

	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	if got := leftoverPIDs(t, session); !slices.Equal(got, []int{pid}) {
		t.Errorf("closed terminal: %v, want %d", got, pid)
	}
	if got := leftoverPIDs(t, session+"-other"); !slices.Contains(got, foreign) || slices.Contains(got, pid) {
		t.Errorf("other session: %v", got)
	}
}

func TestEndLeftovers(t *testing.T) {
	// It ignores the friendly stages, so only the last one ends it.
	cmd := exec.Command("/bin/sh", "-c", `trap '' HUP TERM; echo ready; exec sleep 300`)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, out)
		_ = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-done })
	var st procStat
	testutil.WaitFor(t, wait, "the program", func() bool {
		args, ok := processArgs(cmd.Process.Pid)
		st, _ = readStat(cmd.Process.Pid)
		return ok && args[0] == "sleep"
	})

	found := Leftover{ID: ProcessID{PID: cmd.Process.Pid, Start: st.start}}
	reused := found
	reused.ID.Start++ // the pid names another process than the one found
	if left := EndLeftovers([]Leftover{reused}); len(left) != 0 || !running(found.ID) {
		t.Fatalf("a reused pid: left %v, running %v", left, running(found.ID))
	}
	if left := EndLeftovers([]Leftover{found}); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
	testutil.WaitFor(t, wait, "the end", func() bool { return !running(found.ID) })
}
