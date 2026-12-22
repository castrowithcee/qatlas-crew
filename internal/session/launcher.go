package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// A launcher is a short-lived process that another service runs for the
// client. It fetches the environment of the client, starts the server just as
// the client would, and tells the client how the server fares until the client
// hangs up. Without the client it starts nothing, so a launcher that comes too
// late never adds a second server.

// LauncherFlag is followed by the address of the client on the command line of
// a launcher.
const LauncherFlag = "--launch-for"

// handoverTimeout is how long a launcher may take from its first contact to
// the start of the server. With launcherTimeout it stays below startTimeout.
const handoverTimeout = startTimeout / 3

// killRequest asks a launcher to end the server. Other bytes mean nothing.
const killRequest = 'k'

// errNoLauncher means that no server comes of the attempt, now or later.
var errNoLauncher = errors.New("no launcher has started the server")

// launched is what a launcher tells first. The second message is whether the
// server ended with status 0, once it has ended.
type launched struct {
	PID   int
	Error string
}

// askLauncher waits at l for a launcher until the deadline and has it start
// the server with env. It closes l.
func askLauncher(l proto.Listener, env []string, deadline time.Time) (*process, error) {
	limit := time.AfterFunc(time.Until(deadline), func() { _ = l.Close() })
	rw, err := l.Accept()
	limit.Stop()
	_ = l.Close()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNoLauncher, err)
	}
	stuck := time.AfterFunc(handoverTimeout, func() { _ = rw.Close() })
	defer stuck.Stop()
	in := json.NewDecoder(rw)
	var first launched
	if err = sendEnvironment(rw, env); err == nil {
		err = in.Decode(&first)
	}
	if err == nil && first.Error != "" {
		err = fmt.Errorf("%w: %s", errNoLauncher, first.Error)
	}
	if err != nil {
		_ = rw.Close()
		return nil, fmt.Errorf("the launcher failed: %w", err)
	}
	p := &process{
		pid: first.PID,
		// The launcher is the parent, so it cannot hit another process.
		kill:    func() { _, _ = rw.Write([]byte{killRequest}) },
		ended:   make(chan struct{}),
		release: func() { _ = rw.Close() },
	}
	go func() {
		// Without an answer the server may still run.
		if in.Decode(&p.ok) == nil {
			close(p.ended)
		}
	}()
	return p, nil
}

// RunLauncher makes this process the launcher for the server of the session
// called name. The client waits at addr.
func RunLauncher(name, addr string) error {
	rw, err := proto.Dial(addr)
	if err != nil {
		return err
	}
	defer rw.Close()
	limit := time.AfterFunc(startTimeout, func() { _ = rw.Close() })
	defer limit.Stop()
	if err := receiveEnvironment(rw); err != nil {
		return err
	}
	out := json.NewEncoder(rw)
	server, err := launchNamed(name)
	if err != nil {
		_ = out.Encode(launched{Error: err.Error()})
		return err
	}
	hungUp := make(chan struct{})
	go func() {
		defer close(hungUp)
		for b := make([]byte, 1); ; {
			if _, err := rw.Read(b); err != nil {
				return
			}
			if b[0] == killRequest {
				server.kill()
			}
		}
	}()
	_ = out.Encode(launched{PID: server.pid})
	select {
	case <-server.ended:
		_ = out.Encode(server.ok)
		<-hungUp // closing the channel could discard what is not read yet
	case <-hungUp:
	}
	return nil
}

// launchNamed starts the server from the environment of this process.
func launchNamed(name string) (*process, error) {
	layout, err := store.Home()
	if err != nil {
		return nil, err
	}
	s, err := Open(layout, name)
	if err != nil {
		return nil, err
	}
	c, err := s.command(ServerCommand)
	if err != nil {
		return nil, err
	}
	defer c.log.Close()
	return launchDirect(c)
}
