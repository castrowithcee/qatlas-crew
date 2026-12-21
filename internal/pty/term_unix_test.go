//go:build unix

package pty

import (
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const wait = 10 * time.Second

// output collects everything a terminal prints.
type output struct {
	mu  sync.Mutex
	buf strings.Builder
	eof bool
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

func (o *output) ended() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.eof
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
	out := &output{}
	pids := &[]int{term.(*unixTerm).pid}
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := term.Read(b)
			out.mu.Lock()
			out.buf.Write(b[:n])
			if err != nil {
				out.eof = true
			}
			out.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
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

func waitOutput(t *testing.T, o *output, want string) {
	t.Helper()
	testutil.WaitFor(t, wait, "output "+strconv.Quote(want), func() bool { return strings.Contains(o.String(), want) })
}

func TestReadWriteAndExit(t *testing.T) {
	term, out, _ := start(t, `read x; echo got:$x`)
	if _, err := term.Write([]byte("hi\n")); err != nil {
		t.Fatal(err)
	}
	waitOutput(t, out, "got:hi")
	res, err := term.Wait()
	if err != nil || res != (Result{}) {
		t.Fatalf("Wait = %+v, %v", res, err)
	}
	testutil.WaitFor(t, wait, "EOF after the program ended", out.ended)
	if _, err := term.Write([]byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("Write after end: %v", err)
	}
	if err := term.Resize(Size{Cols: 10, Rows: 10}); !errors.Is(err, ErrClosed) {
		t.Fatalf("Resize after end: %v", err)
	}
	if _, err := term.Foreground(); !errors.Is(err, ErrNoForeground) {
		t.Fatalf("Foreground after end: %v", err)
	}
	if err := term.Kill(); err != nil {
		t.Fatalf("Kill after end: %v", err)
	}
	if err := term.Kill(); err != nil {
		t.Fatalf("second Kill: %v", err)
	}
}

func TestExitCode(t *testing.T) {
	term, _, _ := start(t, `exit 7`)
	if res, _ := term.Wait(); res != (Result{ExitCode: 7}) {
		t.Fatalf("Wait = %+v", res)
	}
}

func TestResize(t *testing.T) {
	term, out, _ := start(t, `stty size; read x; stty size`)
	waitOutput(t, out, "24 80")
	if err := term.Resize(Size{Cols: 100, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	term.Write([]byte("\n"))
	waitOutput(t, out, "30 100")
	if term.Resize(Size{Cols: 0, Rows: 5}) == nil {
		t.Fatal("zero size accepted")
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("TMUX", "/tmp/x,1,0")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "abc")
	term, out, _ := start(t, `echo "[${TMUX-unset}][${CLAUDECODE-unset}][${CLAUDE_CODE_SESSION_ID-unset}][$TERM][$QCREW][$QCREW_PANE_ID]"`, "QCREW_PANE_ID=p1")
	waitOutput(t, out, "[unset][unset][unset][xterm-256color][1][p1]")
	_, _ = term.Wait()
}

func TestStartErrors(t *testing.T) {
	if _, err := Start(Options{Command: []string{"/nonexistent/program"}}); err == nil {
		t.Fatal("missing program started")
	}
}

var childPID = regexp.MustCompile(`child=(\d+)`)

func childPIDs(o *output) []int {
	var pids []int
	for _, m := range childPID.FindAllStringSubmatch(o.String(), -1) {
		pid, _ := strconv.Atoi(m[1])
		pids = append(pids, pid)
	}
	return pids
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

func TestInputNeverBlocksOutput(t *testing.T) {
	term, out, _ := start(t, `while :; do echo tick; sleep 0.1; done`)
	waitOutput(t, out, "tick")
	chunk := make([]byte, 4096)
	var full bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 3*InputQueueSize; i++ {
			if _, err := term.Write(chunk); errors.Is(err, ErrInputFull) {
				full = true
				return
			}
		}
	}()
	testutil.WaitFor(t, wait, "writer to finish without blocking", func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
	if !full {
		t.Fatal("a program that never reads did not fill the queue")
	}
	before := strings.Count(out.String(), "tick")
	testutil.WaitFor(t, wait, "output after the flood", func() bool { return strings.Count(out.String(), "tick") > before })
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
