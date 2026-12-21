//go:build unix

package pty

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"

	cpty "github.com/creack/pty"
)

// unixTerm is a program on a pseudoterminal master. The program is the leader
// of its own session, so signals reach everything it started.
type unixTerm struct {
	master *os.File
	pid    int
	in     *inputQueue

	ended    chan struct{} // closed when the program has been waited for
	res      Result
	waitErr  error
	killOnce sync.Once
	killErr  error
}

func startNative(opts Options) (Terminal, error) {
	cmd := exec.Command(opts.Command[0], opts.Command[1:]...)
	cmd.Dir = opts.Dir
	cmd.Env = BuildEnv(os.Environ(), opts.Env, opts.Version)
	master, err := cpty.StartWithSize(cmd, winsize(opts.Size))
	if err != nil {
		return nil, err
	}
	t := &unixTerm{
		master: master,
		pid:    cmd.Process.Pid,
		in:     newInputQueue(master, InputQueueSize),
		ended:  make(chan struct{}),
	}
	go t.reap(cmd)
	return t, nil
}

func winsize(s Size) *cpty.Winsize { return &cpty.Winsize{Cols: s.Cols, Rows: s.Rows} }

func (t *unixTerm) reap(cmd *exec.Cmd) {
	t.waitErr = cmd.Wait()
	var exit *exec.ExitError
	if errors.As(t.waitErr, &exit) {
		t.waitErr = nil // a non-zero status is a result, not an error
	}
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && st.Signaled() {
		t.res = Result{ExitCode: -1, Signal: int(st.Signal())}
	} else {
		t.res = Result{ExitCode: cmd.ProcessState.ExitCode()}
	}
	t.in.Close()
	close(t.ended)
}

func (t *unixTerm) Read(p []byte) (int, error) {
	n, err := t.master.Read(p)
	// EIO is how the master reports that every slave handle is closed.
	if errors.Is(err, syscall.EIO) || errors.Is(err, os.ErrClosed) {
		err = io.EOF
	}
	return n, err
}

func (t *unixTerm) Write(p []byte) (int, error) { return t.in.Write(p) }

func (t *unixTerm) Resize(s Size) error {
	if s.Cols == 0 || s.Rows == 0 {
		return errors.New("pty: invalid size")
	}
	select {
	case <-t.ended:
		return ErrClosed
	default:
	}
	if err := cpty.Setsize(t.master, winsize(s)); err != nil {
		if errors.Is(err, os.ErrClosed) {
			return ErrClosed
		}
		return err
	}
	return nil
}

func (t *unixTerm) Wait() (Result, error) {
	<-t.ended
	return t.res, t.waitErr
}

// processFromArgs builds a Process from an argument vector.
func processFromArgs(args []string) Process {
	name := args[0]
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	return Process{Name: strings.TrimPrefix(name, "-"), Args: args}
}
