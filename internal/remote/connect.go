package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// connectTimeout is how long it may take until the other side answers,
// including the start of its server.
const connectTimeout = 40 * time.Second

// Connect reaches the server of a session on the target, which qcrew there
// starts when none runs. It never asks for anything, see Authenticate. Closing
// the connection ends ssh and leaves the server running. ctx limits only the
// connecting.
func (s SSH) Connect(ctx context.Context, sessionName string, capabilities ...string) (*proto.Conn, error) {
	return s.connect(ctx, sessionName, "", capabilities)
}

// Join is Connect to a server that runs already. Without one the error is of kind ErrNotRunning.
func (s SSH) Join(ctx context.Context, sessionName string) (*proto.Conn, error) {
	return s.connect(ctx, sessionName, " "+JoinArgument, nil)
}

func (s SSH) connect(ctx context.Context, sessionName, mode string, capabilities []string) (*proto.Conn, error) {
	if _, err := session.Open(s.Layout, sessionName); err != nil { // the name goes into a shell command
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	t, err := s.start(shell("exec qcrew " + BridgeCommand + " " + sessionName + mode))
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, t.kill)
	conn, err := handshake(t, capabilities)
	if !stop() {
		err = &Error{Target: s.Target, Kind: ErrUnreachable, Status: -1, Detail: "no answer: " + ctx.Err().Error()}
	}
	if err != nil {
		_ = t.Close()
		return nil, err
	}
	return conn, nil
}

func handshake(t *stream, capabilities []string) (*proto.Conn, error) {
	if err := t.skipPreamble(); err != nil {
		return nil, err
	}
	conn, err := proto.ClientHandshake(t, proto.Hello{
		Version: proto.Version, MinVersion: proto.MinVersion,
		Capabilities: capabilities, Program: buildinfo.Version,
	})
	var broken *Error
	var refused *proto.Error
	switch {
	case err == nil || errors.As(err, &broken):
		return conn, err
	case errors.As(err, &refused): // its text comes from the other machine
		return nil, fmt.Errorf("%s: the server there refused: %s", t.target, clean(refused.Message))
	}
	// The stream ended: ssh knows why.
	if why := t.failure(); why != nil {
		return nil, why
	}
	return nil, fmt.Errorf("%s: %s", t.target, clean(err.Error()))
}

// Run runs a command line with /bin/sh on the target, with stdin, which may be
// nil, and stdout. It never asks for anything. A command that fails returns an
// *Error of kind ErrFailed. What it writes to stdout is not cleaned.
func (s SSH) Run(ctx context.Context, command string, stdin io.Reader, stdout io.Writer) error {
	t, err := s.start(shell(`printf '\n%s\n' ` + readyMarker + "\n" + command))
	if err != nil {
		return err
	}
	defer t.Close()
	stop := context.AfterFunc(ctx, t.kill)
	defer stop()
	go func() {
		if stdin != nil {
			_, _ = io.Copy(t.in, stdin) // a command may end without reading all
		}
		_ = t.in.Close()
	}()
	if err = t.skipPreamble(); err == nil {
		if _, err = io.Copy(stdout, t); err == nil {
			err = t.failure()
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// Authenticate logs in with ssh in this terminal, where ssh itself asks for
// what it needs. With Managed the login then serves later calls for a while,
// except on Windows, where ssh cannot share connections.
func (s SSH) Authenticate(ctx context.Context, stdin *os.File, stdout, stderr io.Writer) error {
	cmd, err := s.command(ctx, true, "exit")
	if err != nil {
		return err
	}
	var said head
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, io.MultiWriter(stderr, &said)
	err = cmd.Run()
	if err == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	if cmd.ProcessState == nil {
		return &Error{Target: s.Target, Kind: ErrUnreachable, Status: -1, Detail: clean(err.Error())}
	}
	status := cmd.ProcessState.ExitCode()
	if status == 0 { // only a shared connection still held the pipe
		return nil
	}
	// ssh has shown its words already.
	return &Error{Target: s.Target, Kind: classify(status, said.String(), false), Status: status}
}
