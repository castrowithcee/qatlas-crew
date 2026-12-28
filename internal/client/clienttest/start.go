package clienttest

import (
	"errors"
	"net"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Start returns a server and the client's end of the connection to it. setup
// prepares the session, nil leaves it empty. An older server lacks capabilities.
func Start(t testing.TB, setup func(*state.Session), lacks ...string) (*Server, *proto.Conn) {
	t.Helper()
	return StartOn(t, "", setup, lacks...)
}

// StartOn is Start with a server that names its operating system. An empty one
// stands for a server too old to name it.
func StartOn(t testing.TB, os string, setup func(*state.Session), lacks ...string) (*Server, *proto.Conn) {
	t.Helper()
	return start(t, os, "test", setup, lacks)
}

// StartVersion is Start with a server of the program version given.
func StartVersion(t testing.TB, version string, setup func(*state.Session), lacks ...string) (*Server, *proto.Conn) {
	t.Helper()
	return start(t, "", version, setup, lacks)
}

func start(t testing.TB, os, program string, setup func(*state.Session), lacks []string) (*Server, *proto.Conn) {
	t.Helper()
	near, far := net.Pipe()
	s := &Server{t: t, line: &line{Conn: near}, session: state.New(), info: map[state.ID]api.Pane{}, refuse: map[string]string{},
		agents: map[state.ID]string{}, git: map[state.ID]api.Git{},
		folders: map[state.ID]api.GitFolder{}}
	if setup != nil {
		setup(s.session)
	}
	hello := proto.Hello{
		Version: proto.Version, MinVersion: proto.MinVersion,
		Capabilities: capabilities(lacks), Program: program, OS: os,
	}
	ready := make(chan error, 1)
	go func() {
		var err error
		s.conn, err = proto.ServerHandshake(s.line, hello)
		ready <- err
	}()
	conn, err := proto.ClientHandshake(&clientEnd{far, s.line}, hello)
	if err = errors.Join(err, <-ready); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		s.serve()
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		_ = s.conn.Close()
		<-ended
	})
	return s, conn
}
