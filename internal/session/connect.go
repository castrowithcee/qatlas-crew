package session

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	// startTimeout is how long a server may take until it answers.
	startTimeout = 15 * time.Second
)

// ErrOtherVersion means a server answered but speaks another protocol.
var ErrOtherVersion = errors.New("its server speaks another protocol version")

// Address is where the server of the session listens: the path of a socket, on
// Windows the name of a pipe.
func (s *Session) Address() (string, error) { return s.address() }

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
		return fmt.Errorf("%w (%w)", ErrOtherVersion, err)
	}
	return err
}

// explain turns an error of dial into one for people.
func (s *Session) explain(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrOtherVersion):
		return fmt.Errorf("session %q: %w. Replace the server with 'qcrew session restart %s', which keeps the programs, or end %s",
			s.name, err, s.name, describeHolder(s.lockFile()))
	}
	return fmt.Errorf("session %q does not answer: %w. See %s, or end %s and attach again",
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
	if err == nil || errors.Is(err, ErrOtherVersion) {
		return conn, err
	}
	if running, lerr := isLocked(s.lockFile()); lerr == nil && !running {
		return nil, fmt.Errorf("session %q: %w", s.name, ErrNotRunning)
	}
	return nil, err
}

// Stream starts the server as Start does and returns a connection on which
// nothing is negotiated yet, for passing on to a client elsewhere. A server of
// another version is passed on too: it tells that client itself.
func (s *Session) Stream() (io.ReadWriteCloser, error) {
	conn, err := s.Start()
	switch {
	case err == nil:
		_ = conn.Close()
	case !errors.Is(err, ErrOtherVersion):
		return nil, err
	}
	addr, err := s.address()
	if err != nil {
		return nil, err
	}
	return proto.Dial(addr)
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
		if err == nil || errors.Is(err, ErrOtherVersion) {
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
		if server == nil {
			if err := s.checkHolder(); err != nil {
				return nil, err
			}
		}
		if server, err = s.launchOnce(server, ServerCommand, launch); err != nil {
			return nil, err
		}
		time.Sleep(pollInterval)
	}
}

// launchOnce starts a server, or the holder, unless the one started before is
// still on its way. One that ended well has found another one, which may be
// gone again.
func (s *Session) launchOnce(p *process, role string, launch func(launchCommand) (*process, error)) (*process, error) {
	if p != nil {
		select {
		case <-p.ended:
			p.letGo()
			if !p.ok {
				return nil, fmt.Errorf("the %s of session %q could not start. See %s", role, s.name, s.LogFile())
			}
		default:
			return p, nil
		}
	}
	c, err := s.command(role)
	if err != nil {
		return nil, err
	}
	defer c.log.Close()
	p, err = launch(c)
	if err != nil {
		return nil, fmt.Errorf("start the %s of session %q: %w", role, s.name, err)
	}
	return p, nil
}
