package remote

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/session"
)

const (
	// readyMarker is the line after which the output is that of qcrew. A login
	// shell may write anything before it.
	readyMarker = "qcrew-remote-ready:1"
	// renewalLine starts a line before that one with a session.Renewal as JSON. Older versions leave it out.
	renewalLine = "qcrew-remote-renewal:1 "
	maxPreamble = 64 << 10
	maxStderr   = 16 << 10
	// closeGrace is how long ssh may take to end by itself.
	closeGrace = 2 * time.Second
	// pipeGrace is how long the pipes stay open after ssh has ended, if a
	// process it has started keeps them.
	pipeGrace = time.Second
)

// head keeps the start of what is written and drops the rest.
type head struct {
	mu  sync.Mutex
	b   []byte
	max int // 0 for maxStderr
}

func (h *head) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.b = append(h.b, p[:min(len(p), cmp.Or(h.max, maxStderr)-len(h.b))]...)
	return len(p), nil
}

func (h *head) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return string(h.b)
}

// stream is the byte stream to a command on the target, through one ssh
// process that ends with it.
type stream struct {
	target  string
	config  string
	program string
	cmd     *exec.Cmd
	in      *os.File
	outRaw  *os.File
	out     *bufio.Reader
	stderr  head
	ready   bool // the marker has been read
	// renewal is what the bridge says about an older server before the marker.
	renewal session.Renewal
	done    chan struct{} // closed when ssh has ended
}

// start runs command on the target without a terminal to ask in.
func (s SSH) start(command string) (t *stream, err error) {
	if s.ReadOnly {
		if _, err := s.program(); err != nil {
			return nil, err
		}
		if s.quiet, err = s.quietConfig(); err != nil {
			return nil, err
		}
		defer func() {
			if err != nil {
				_ = os.Remove(s.quiet)
			}
		}()
	}
	// Not bound to a context: the stream lives longer than its start.
	cmd, err := s.command(context.Background(), false, command)
	if err != nil {
		return nil, err
	}
	background(cmd)
	if s.ReadOnly {
		readBy(cmd, s.quiet)
		killTree(cmd)
	}
	// Own pipes: Wait must not close them while they are read.
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_, _ = inR.Close(), inW.Close()
		return nil, err
	}
	t = &stream{target: s.Target, config: s.Config, program: s.Program, cmd: cmd, in: inW, outRaw: outR, out: bufio.NewReader(outR), done: make(chan struct{})}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = inR, outW, &t.stderr
	err = cmd.Start()
	_, _ = inR.Close(), outW.Close()
	if err != nil {
		_, _ = inW.Close(), outR.Close()
		return nil, &Error{Target: s.Target, Config: s.Config, Program: s.Program, Kind: ErrUnreachable, Status: -1, Detail: Clean(err.Error())}
	}
	go func() {
		_ = cmd.Wait()
		if s.quiet != "" {
			_ = os.Remove(s.quiet)
		}
		close(t.done)
		time.AfterFunc(pipeGrace, func() { _ = outR.Close() })
	}()
	return t, nil
}

// reach is start up to the marker of the target, with the input closed if there is none to send. ctx ends ssh until
// stop is called. Without a stream there is nothing to close; with one it is returned along with an error.
func (s SSH) reach(ctx context.Context, line string, noInput bool) (t *stream, stop func() bool, err error) {
	for {
		if t, err = s.start(line); err != nil {
			return nil, nil, err
		}
		if noInput {
			_ = t.in.Close()
		}
		stop = context.AfterFunc(ctx, t.kill)
		err = t.skipPreamble()
		// A shared connection hides why a proxy ended. Once without it, ssh tells.
		if s.Apart || !s.Shares() || ctx.Err() != nil || !proxyHidesWhy(err) {
			return t, stop, err
		}
		stop()
		_ = t.Close()
		s.Apart = true
	}
}

func (t *stream) kill() {
	if t.cmd.Cancel == nil || t.cmd.Cancel() != nil {
		_ = t.cmd.Process.Kill()
	}
}

// skipPreamble reads up to and including the marker line.
func (t *stream) skipPreamble() error {
	var line []byte
	for read := 0; read < maxPreamble; read++ {
		b, err := t.out.ReadByte()
		if err != nil {
			return t.failure()
		}
		if b != '\n' {
			line = append(line, b)
			continue
		}
		if string(line) == readyMarker || string(line) == readyMarker+"\r" {
			t.ready = true
			return nil
		}
		if told, ok := bytes.CutPrefix(line, []byte(renewalLine)); ok {
			t.renewal = readRenewal(told)
		}
		line = line[:0]
	}
	t.kill()
	<-t.done
	return &Error{Target: t.target, Config: t.config, Program: t.program, Kind: ErrFailed, Status: -1,
		Detail: "the login shell there writes too much before qcrew answers"}
}

// readRenewal reads what another machine wrote. What cannot be read is nothing.
func readRenewal(line []byte) session.Renewal {
	var r session.Renewal
	if json.Unmarshal(line, &r) != nil {
		return session.Renewal{}
	}
	return session.Renewal{Version: Clean(r.Version), Kept: Clean(r.Kept)}
}

// failure waits for the end of ssh and says why it ended. It is nil if the
// command ended well after it had answered.
func (t *stream) failure() error {
	select {
	case <-t.done:
	case <-time.After(closeGrace):
		t.kill()
		<-t.done
	}
	status, stderr := t.cmd.ProcessState.ExitCode(), t.stderr.String()
	if status == 0 && t.ready {
		return nil
	}
	told := false
	if status >= 0 && status != exitSSH {
		if rest, own, ok := ownStatus(stderr); ok {
			stderr, status, told = rest, own, true
		}
	}
	return &Error{Target: t.target, Config: t.config, Program: t.program, Kind: classify(status, stderr, t.ready), Status: status, Detail: Clean(stderr),
		mute: !t.ready && !told && status >= 0 && status != exitSSH}
}

func (t *stream) Read(p []byte) (int, error) {
	n, err := t.out.Read(p)
	if err == nil {
		return n, nil
	}
	if why := t.failure(); why != nil {
		return n, why
	}
	return n, io.EOF
}

func (t *stream) Write(p []byte) (int, error) { return t.in.Write(p) }

// Close ends ssh and waits for it. The command on the target sees the end of
// its input.
func (t *stream) Close() error {
	_ = t.in.Close()
	select {
	case <-t.done:
	case <-time.After(closeGrace):
		t.kill()
		<-t.done
	}
	_ = t.outRaw.Close()
	return nil
}
