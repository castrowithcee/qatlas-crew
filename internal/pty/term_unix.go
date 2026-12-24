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

func winsize(s Size) *cpty.Winsize {
	x, y := s.Pixels()
	return &cpty.Winsize{Cols: s.Cols, Rows: s.Rows, X: x, Y: y}
}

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

// Dir follows herdr (src/pane.rs), Apache-2.0: the program in the foreground
// says where the user is. One of another user does not tell, then the program
// the terminal was started with does.
func (t *unixTerm) Dir() string {
	select {
	case <-t.ended:
		return ""
	default:
	}
	if pgrp, err := t.foregroundGroup(); err == nil && pgrp > 0 && pgrp != t.pid {
		if dir := existingDir(processDir(pgrp)); dir != "" {
			return dir
		}
	}
	return existingDir(processDir(t.pid))
}

// The system goes on naming a deleted directory.
func existingDir(dir string) string {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	return dir
}

func (t *unixTerm) Wait() (Result, error) {
	<-t.ended
	return t.res, t.waitErr
}

func (t *unixTerm) Others() ([]Process, error) {
	select {
	case <-t.ended:
		return nil, ErrNoForeground
	default:
	}
	var out []Process
	for _, pid := range t.targets() {
		switch {
		case pid < 0: // only process groups are known here
			return nil, ErrNoForeground
		case pid == t.pid || len(out) == maxJob:
		default:
			var p Process
			if args, ok := processArgs(pid); ok {
				p = processFromArgs(args)
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// processFromArgs builds a Process from an argument vector.
func processFromArgs(args []string) Process {
	name := args[0]
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	return Process{Name: strings.TrimPrefix(name, "-"), Args: args}
}

func (t *unixTerm) Foreground() (Process, error) {
	_, p, err := t.foreground()
	return p, err
}

// foreground returns the foreground process group and its leader. A group
// whose leader is gone is reported as not determinable.
func (t *unixTerm) foreground() (int, Process, error) {
	select {
	case <-t.ended:
		return 0, Process{}, ErrNoForeground
	default:
	}
	pgrp, err := t.foregroundGroup()
	if err != nil || pgrp <= 0 {
		return 0, Process{}, ErrNoForeground
	}
	args, ok := processArgs(pgrp) // the group id is the pid of its leader
	if !ok {
		return 0, Process{}, ErrNoForeground
	}
	p := processFromArgs(args)
	p.Own = pgrp == t.pid
	return pgrp, p, nil
}

func (t *unixTerm) ForegroundJob() ([]Process, error) {
	pgrp, leader, err := t.foreground()
	if err != nil {
		return nil, err
	}
	job := []Process{leader}
	for _, pid := range groupMembers(pgrp) {
		if args, ok := processArgs(pid); ok && pid != pgrp {
			p := processFromArgs(args)
			p.Own = pid == t.pid
			job = append(job, p)
		}
	}
	return job, nil
}
