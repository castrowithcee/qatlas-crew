package session

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	// startTimeout is how long a server may take until it answers.
	startTimeout = 15 * time.Second
	// stopTimeout is longer than a server takes to end stubborn programs.
	stopTimeout = 30 * time.Second
)

// errOtherVersion means a server answered but speaks another protocol.
var errOtherVersion = errors.New("its server speaks another protocol version")

// dial connects to the server at the address of the session, if there is one,
// and negotiates.
func (s *Session) dial(deadline time.Time, capabilities []string) (*proto.Conn, error) {
	addr, err := s.address()
	if err != nil {
		return nil, err
	}
	rw, err := proto.Dial(addr)
	if err != nil {
		return nil, err
	}
	limit := time.AfterFunc(time.Until(deadline), func() { _ = rw.Close() })
	conn, err := proto.ClientHandshake(rw, proto.Hello{
		Version: proto.Version, MinVersion: proto.MinVersion,
		Capabilities: capabilities, Program: buildinfo.Version,
	})
	if !limit.Stop() && err == nil {
		err = errors.New("the server did not answer in time")
	}
	if err != nil {
		_ = rw.Close()
		return nil, asOtherVersion(err)
	}
	return conn, nil
}

// asOtherVersion marks answers that a server of this version never gives.
func asOtherVersion(err error) error {
	var refused *proto.Error
	if errors.As(err, &refused) || errors.Is(err, proto.ErrVersion) || errors.Is(err, proto.ErrBadFrame) ||
		errors.Is(err, proto.ErrFrameTooLarge) || errors.Is(err, proto.ErrBadMessage) {
		return fmt.Errorf("%w (%w)", errOtherVersion, err)
	}
	return err
}

// explain turns an error of dial into one for people.
func (s *Session) explain(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errOtherVersion):
		return fmt.Errorf("session %q: %w. Stop it with the qcrew that started it, or end %s, which also ends its programs",
			s.name, err, describeHolder(s.lockFile()))
	}
	return fmt.Errorf("session %q does not answer: %w. See %s, or end %s, which also ends its programs",
		s.name, err, s.LogFile(), describeHolder(s.lockFile()))
}

// Connect connects to the running server of the session and offers it the
// given capabilities. It returns ErrUnknown or ErrNotRunning if there is none.
func (s *Session) Connect(capabilities ...string) (*proto.Conn, error) {
	conn, err := s.connect(capabilities)
	if errors.Is(err, ErrUnknown) || errors.Is(err, ErrNotRunning) {
		return nil, err
	}
	return conn, s.explain(err)
}

func (s *Session) connect(capabilities []string) (*proto.Conn, error) {
	if err := s.mustExist(); err != nil {
		return nil, err
	}
	conn, err := s.dial(time.Now().Add(startTimeout), capabilities)
	if err == nil || errors.Is(err, errOtherVersion) {
		return conn, err
	}
	if running, lerr := isLocked(s.lockFile()); lerr == nil && !running {
		return nil, fmt.Errorf("session %q: %w", s.name, ErrNotRunning)
	}
	return nil, err
}

// Start connects like Connect, and first starts a server in the background if
// none runs. The server does not depend on this process or its terminal.
// Whoever starts at the same time ends up at the same server.
func (s *Session) Start(capabilities ...string) (*proto.Conn, error) {
	deadline := time.Now().Add(startTimeout)
	if err := s.layout.Ensure(); err != nil {
		return nil, err
	}
	if _, err := s.exists(); err != nil {
		return nil, err
	}
	if _, err := s.address(); err != nil {
		return nil, err
	}
	var server *process
	defer func() { server.letGo() }()
	for {
		conn, err := s.dial(deadline, capabilities)
		if err == nil || errors.Is(err, errOtherVersion) {
			// A server that came too late must not take over once the one that
			// answered has been stopped.
			if server != nil && server.pid != readPID(s.lockFile()) {
				server.kill()
			}
			return conn, s.explain(err)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("the server of session %q was not ready within %s (%w). See %s",
				s.name, startTimeout, err, s.LogFile())
		}
		if server, err = s.launchOnce(server); err != nil {
			return nil, err
		}
		time.Sleep(pollInterval)
	}
}

// launchOnce starts a server unless the one started before is still on its
// way. One that ended well has found another server, which may be gone again.
func (s *Session) launchOnce(server *process) (*process, error) {
	if server != nil {
		select {
		case <-server.ended:
			server.letGo()
			if !server.ok {
				return nil, fmt.Errorf("the server of session %q could not start. See %s", s.name, s.LogFile())
			}
		default:
			return server, nil
		}
	}
	c, err := s.command()
	if err != nil {
		return nil, err
	}
	defer c.log.Close()
	server, err = launch(c)
	if err != nil {
		return nil, fmt.Errorf("start the server of session %q: %w", s.name, err)
	}
	return server, nil
}

// Stop ends the server of the session with all its programs, and returns when
// the server process is gone.
func (s *Session) Stop() error {
	deadline := time.Now().Add(stopTimeout)
	conn, err := s.connect(nil)
	switch {
	case errors.Is(err, ErrUnknown), errors.Is(err, ErrNotRunning):
		return err
	case errors.Is(err, errOtherVersion):
		return s.explain(err)
	case err == nil:
		err = requestStop(conn, deadline)
	}
	// A server that does not answer may be stopping already.
	for {
		running, lerr := isLocked(s.lockFile())
		if lerr != nil || !running {
			return lerr
		}
		if time.Now().After(deadline) {
			if err == nil {
				err = errors.New("it did not stop in time")
			}
			return s.explain(err)
		}
		time.Sleep(pollInterval)
	}
}

// requestStop returns when the server has closed the connection.
func requestStop(conn *proto.Conn, deadline time.Time) error {
	defer conn.Close()
	limit := time.AfterFunc(time.Until(deadline), func() { _ = conn.Close() })
	defer limit.Stop()
	if err := conn.Send(&proto.Message{Kind: proto.KindRequest, ID: 1, Method: api.MethodServerStop}); err != nil {
		return err
	}
	for {
		in, err := conn.Recv()
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return err
		case in.Message != nil && in.Message.Error != nil:
			return in.Message.Error
		}
	}
}
