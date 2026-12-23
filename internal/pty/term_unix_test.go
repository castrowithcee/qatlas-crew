//go:build unix

package pty

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	cpty "github.com/creack/pty"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

var scripts = testScripts{
	readLine: `read x; echo got:$x`,
	exit7:    `exit 7`,
	size:     `stty size | tr ' ' x; read x; stty size | tr ' ' x`,
	env:      `echo "[${TMUX-unset}][${CLAUDECODE-unset}][${CLAUDE_CODE_SESSION_ID-unset}][$TERM][$QCREW][$QCREW_PANE_ID]"`,
	tick:     `while :; do echo tick; sleep 0.1; done`,
}

// start runs a program in a terminal with a private HOME. At the end of the
// test it kills the terminal and proves that no process of the session, and
// none of the tracked pids, is left.
func start(t *testing.T, script string, extra ...string) (Terminal, *output, *[]int) {
	t.Helper()
	return startCommand(t, []string{"/bin/sh", "-c", script}, extra...)
}

func startCommand(t *testing.T, command []string, extra ...string) (Terminal, *output, *[]int) {
	t.Helper()
	home := t.TempDir()
	term, err := Start(Options{
		Command: command,
		Dir:     home,
		Env:     append([]string{"HOME=" + home, "ENV="}, extra...),
	})
	return track(t, term, err)
}

func track(t *testing.T, term Terminal, err error) (Terminal, *output, *[]int) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	out := readAll(term)
	pids := &[]int{term.(*unixTerm).pid}
	t.Cleanup(func() {
		if err := term.Kill(); err != nil {
			t.Errorf("Kill: %v", err)
		}
		if left := sessionTargets(term.(*unixTerm).pid, 0); len(left) > 0 {
			t.Errorf("session not empty: %v", left)
		}
		for _, pid := range *pids {
			if alive(pid) {
				t.Errorf("process %d is left", pid)
			}
		}
	})
	return term, out, pids
}

// alive reports whether pid exists and is not a zombie.
func alive(pid int) bool {
	b, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	s := strings.TrimSpace(string(b))
	return err == nil && s != "" && s[0] != 'Z'
}

// A program that ignores hangup and terminate and starts children, which
// inherit the ignoring, only ends with the last stage.
func TestKillIgnoredSignalsAndChildren(t *testing.T) {
	term, out, pids := start(t, `trap '' HUP TERM; sleep 300 & echo child=$!; sleep 300 & echo child=$!; wait`)
	testutil.WaitFor(t, wait, "two children", func() bool { return len(childPIDs(out)) == 2 })
	*pids = append(*pids, childPIDs(out)...)
	begin := time.Now()
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(begin); d > 5*time.Second {
		t.Fatalf("Kill took %s", d)
	}
	res, _ := term.Wait()
	if res != (Result{ExitCode: -1, Signal: int(syscall.SIGKILL)}) {
		t.Fatalf("Wait = %+v", res)
	}
	testutil.WaitFor(t, wait, "EOF after Kill", out.ended)
	if _, err := term.Write([]byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("Write after Kill: %v", err)
	}
}

func TestKillPlainProgramSignalsHangup(t *testing.T) {
	term, out, _ := start(t, `echo ready; sleep 300`)
	waitOutput(t, out, "ready")
	term.Kill()
	if res, _ := term.Wait(); res != (Result{ExitCode: -1, Signal: int(syscall.SIGHUP)}) {
		t.Fatalf("Wait = %+v", res)
	}
}

// Jobs of an interactive shell run in their own process group but in the
// session of the terminal.
func TestKillJobInOtherProcessGroup(t *testing.T) {
	term, out, pids := startCommand(t, []string{"/bin/sh", "-i"})
	term.Write([]byte("sleep 300 & echo child=$!\n"))
	testutil.WaitFor(t, wait, "a job", func() bool { return len(childPIDs(out)) > 0 })
	*pids = append(*pids, childPIDs(out)...)
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	for _, pid := range *pids {
		testutil.WaitFor(t, wait, "process "+strconv.Itoa(pid)+" gone", func() bool { return !alive(pid) })
	}
}

func TestForeground(t *testing.T) {
	term, out, _ := start(t, `echo ready; exec sleep 301`)
	waitOutput(t, out, "ready")
	testutil.WaitFor(t, wait, "sleep in the foreground", func() bool {
		p, err := term.Foreground()
		return err == nil && p.Name == "sleep" && len(p.Args) == 2 && p.Args[1] == "301"
	})
	term.Kill()
	if _, err := term.Foreground(); !errors.Is(err, ErrNoForeground) {
		t.Fatalf("Foreground after Kill: %v", err)
	}
}

func TestForegroundJob(t *testing.T) {
	// The commands after sleep keep the shell from replacing itself with it.
	term, out, _ := start(t, `echo ready; sleep 302; echo; echo`)
	waitOutput(t, out, "ready")
	testutil.WaitFor(t, wait, "sleep behind the shell", func() bool {
		job, err := term.ForegroundJob()
		return err == nil && len(job) == 2 && job[0].Own && !job[1].Own && job[1].Name == "sleep"
	})
	term.Kill()
	if _, err := term.ForegroundJob(); !errors.Is(err, ErrNoForeground) {
		t.Fatalf("ForegroundJob after Kill: %v", err)
	}
}

func TestPixelSize(t *testing.T) {
	term, _, _ := start(t, "read x")
	check := func(cols, rows, x, y uint16) {
		t.Helper()
		got, err := cpty.GetsizeFull(term.(*unixTerm).master)
		if err != nil {
			t.Fatal(err)
		}
		if want := (cpty.Winsize{Rows: rows, Cols: cols, X: x, Y: y}); *got != want {
			t.Errorf("winsize %+v, want %+v", *got, want)
		}
	}
	check(80, 24, 640, 384)
	if err := term.Resize(Size{Cols: 100, Rows: 30, CellWidth: 9, CellHeight: 20}); err != nil {
		t.Fatal(err)
	}
	check(100, 30, 900, 600)
}
