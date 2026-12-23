//go:build unix || windows

package pty

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The tests in this file run on every platform with an implementation. Each
// platform test file provides start, which runs a script in its shell and
// proves at the end of the test that no process is left, and scripts.

const wait = 30 * time.Second

// testScripts are the scripts the shared tests run, in the platform's shell.
type testScripts struct {
	readLine string // reads a line x, prints got:<x>
	exit7    string // exits with status 7
	size     string // prints <rows>x<cols>, reads a line, prints it again
	// env prints [TMUX][CLAUDECODE][CLAUDE_CODE_SESSION_ID][TERM][QCREW]
	// [QCREW_PANE_ID] in one line, "unset" for a missing variable.
	env  string
	tick string // prints tick every 100 ms, never reads
}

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

// readAll reads the terminal until it reports an error.
func readAll(term Terminal) *output {
	out := &output{}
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
	return out
}

func waitOutput(t *testing.T, o *output, want string) {
	t.Helper()
	testutil.WaitFor(t, wait, "output "+strconv.Quote(want), func() bool { return strings.Contains(o.String(), want) })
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

func TestReadWriteAndExit(t *testing.T) {
	term, out, _ := start(t, scripts.readLine)
	// Enter is a carriage return on every platform.
	if _, err := term.Write([]byte("hi\r")); err != nil {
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
	term, _, _ := start(t, scripts.exit7)
	if res, _ := term.Wait(); res != (Result{ExitCode: 7}) {
		t.Fatalf("Wait = %+v", res)
	}
}

func TestResize(t *testing.T) {
	term, out, _ := start(t, scripts.size)
	waitOutput(t, out, "24x80")
	if err := term.Resize(Size{Cols: 100, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	term.Write([]byte("\r"))
	waitOutput(t, out, "30x100")
	if term.Resize(Size{Cols: 0, Rows: 5}) == nil {
		t.Fatal("zero size accepted")
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("TMUX", "/tmp/x,1,0")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "abc")
	term, out, _ := start(t, scripts.env, "QCREW_PANE_ID=p1")
	waitOutput(t, out, "[unset][unset][unset][xterm-256color][1][p1]")
	_, _ = term.Wait()
}

func TestStartErrors(t *testing.T) {
	if _, err := Start(Options{Command: []string{"/nonexistent/program"}}); err == nil {
		t.Fatal("missing program started")
	}
}

func TestInputNeverBlocksOutput(t *testing.T) {
	term, out, _ := start(t, scripts.tick)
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

func TestSizeInPixels(t *testing.T) {
	for _, c := range []struct {
		size Size
		w, h uint16
	}{
		{Size{Cols: 80, Rows: 24}, 640, 384},
		{Size{Cols: 80, Rows: 24, CellWidth: 9}, 640, 384},
		{Size{Cols: 80, Rows: 24}.WithCell(10, 20), 800, 480},
		{Size{Cols: 4096, Rows: 4096}.WithCell(1<<30, 16), 65535, 65535},
	} {
		if w, h := c.size.Pixels(); w != c.w || h != c.h {
			t.Errorf("%+v: %dx%d pixels, want %dx%d", c.size, w, h, c.w, c.h)
		}
	}
}
