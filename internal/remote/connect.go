package remote

import (
	"cmp"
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
// starts when none runs, and replaces when it is older than that qcrew, see
// Renewed. It never asks for anything, see Authenticate. Closing
// the connection ends ssh and leaves the server running. ctx limits only the
// connecting.
func (s SSH) Connect(ctx context.Context, sessionName string, capabilities ...string) (*proto.Conn, error) {
	return s.connect(ctx, sessionName, "", capabilities)
}

// Join is Connect to a server that runs already, which stays as it is. Without one the error is of kind ErrNotRunning.
func (s SSH) Join(ctx context.Context, sessionName string, capabilities ...string) (*proto.Conn, error) {
	return s.connect(ctx, sessionName, " "+JoinArgument, capabilities)
}

// connect runs BridgeCommand on the target, with mode after the name of the session.
func (s SSH) connect(ctx context.Context, sessionName, mode string, capabilities []string) (conn *proto.Conn, err error) {
	if _, err := session.Open(s.Layout, sessionName); err != nil { // the name goes into a shell command
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(s.Timeout, connectTimeout))
	defer cancel()
	args := BridgeCommand + " " + sessionName + mode
	// The bridge itself writes the marker, before it starts anything.
	err = s.understood(commandLine{posixLine("exec qcrew " + args), powershell(startQcrew(args))}, func(line string) error {
		conn, err = s.dial(ctx, line, capabilities)
		return err
	})
	return conn, err
}

func (s SSH) dial(ctx context.Context, line string, capabilities []string) (*proto.Conn, error) {
	t, stop, err := s.reach(ctx, line, false)
	if t == nil {
		return nil, err
	}
	var conn *proto.Conn
	if err == nil {
		conn, err = handshake(t, capabilities)
	}
	if !stop() {
		err = &Error{Target: s.Target, Config: s.Config, Program: s.Program,
			Kind: ErrUnreachable, Status: -1, Detail: "no answer: " + ctx.Err().Error()}
	}
	if err != nil {
		_ = t.Close()
		return nil, err
	}
	if s.Renewed != nil && t.renewal != (session.Renewal{}) {
		s.Renewed(t.renewal)
	}
	return conn, nil
}

func handshake(t *stream, capabilities []string) (*proto.Conn, error) {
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
		return nil, &Error{Target: t.target, Config: t.config, Program: t.program, Kind: ErrOtherVersion, Status: -1,
			Detail: "the server there refused: " + Clean(refused.Message)}
	case errors.Is(err, proto.ErrVersion):
		return nil, &Error{Target: t.target, Config: t.config, Program: t.program, Kind: ErrOtherVersion, Status: -1}
	}
	// The stream ended: ssh knows why.
	if why := t.failure(); why != nil {
		return nil, why
	}
	return nil, fmt.Errorf("%s: %s", t.target, Clean(err.Error()))
}

// run runs a command line on the target that writes the marker first, with stdin, which may be
// nil, and stdout. It never asks for anything. A command that fails returns an
// *Error of kind ErrFailed. What it writes to stdout is not cleaned.
func (s SSH) run(ctx context.Context, line string, stdin io.Reader, stdout io.Writer) error {
	t, stop, err := s.reach(ctx, line, stdin == nil)
	if t == nil {
		return err
	}
	defer t.Close()
	defer stop()
	if err == nil {
		// Only now: an attempt that reach gives up must not have taken any of it.
		if stdin != nil {
			go func() {
				_, _ = io.Copy(t.in, stdin) // a command may end without reading all
				_ = t.in.Close()
			}()
		}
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
		return &Error{Target: s.Target, Config: s.Config, Program: s.Program,
			Kind: ErrUnreachable, Status: -1, Detail: Clean(err.Error())}
	}
	status := cmd.ProcessState.ExitCode()
	if status == 0 { // only a shared connection still held the pipe
		return nil
	}
	// ssh has shown its words already.
	return &Error{Target: s.Target, Config: s.Config, Program: s.Program,
		Kind: classify(status, said.String(), false), Status: status}
}
