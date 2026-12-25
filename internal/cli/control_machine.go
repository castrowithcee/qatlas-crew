package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// openFar connects to the running server on a saved machine. It never asks for
// anything. sessionName is "" for the session saved with the machine.
func openFar(layout store.Layout, ref, sessionName string, capabilities ...string) (*link, error) {
	m, err := remote.Find(layout, ref)
	if errors.Is(err, remote.ErrUnknownMachine) {
		return nil, fmt.Errorf("no saved machine %q, see 'qcrew machine list'", visible(ref, ""))
	}
	if err != nil {
		return nil, err
	}
	word := remote.Word(m.Name)
	if !m.Enabled {
		return nil, fmt.Errorf("machine %q is switched off, see 'qcrew machine enable %s'", m.Name, word)
	}
	if sessionName == "" {
		sessionName = m.Session
	}
	conn, err := sshTo(layout, m.Target, m.SSHConfig).Join(context.Background(), sessionName, capabilities...)
	switch {
	case err == nil:
		return &link{conn: conn, session: sessionName, machine: m.Name}, nil
	case errors.Is(err, remote.ErrNotRunning):
		return nil, fmt.Errorf("session %q does not run on machine %q, start it with '%s'",
			sessionName, m.Name, reopen(m.Target, m.SSHConfig, sessionName))
	case errors.Is(err, remote.ErrAuthRequired):
		err = fmt.Errorf("%w\nLog in with 'qcrew machine reconnect %s'", err, word)
	}
	return nil, farError(err)
}

// farError gives a failed connection to another machine its own exit code.
func farError(err error) error {
	exit, xerr := cobracli.NewExit(ExitMachine, err)
	if xerr != nil {
		return xerr
	}
	return exit
}

// lost is the end of the connection as an error.
func (l *link) lost(err error) error {
	if l.machine == "" {
		return err
	}
	return farError(err)
}

// broken is a connection that ended between a request and its answer. Nothing
// is ever sent twice, so the caller has to know that it may have worked.
func (l *link) broken(method string, err error) error {
	if l.machine != "" && method != api.MethodStateGet {
		err = fmt.Errorf("%w\nThe command was already sent to machine %q and may have taken effect. It is not repeated",
			err, l.machine)
	}
	return l.lost(err)
}

// path is the path as the caller means it. Of another machine only an absolute
// one is clear, in the form of either system.
func (l *link) path(path string) (string, error) {
	if l.machine == "" {
		return callerPath(path)
	}
	drive := len(path) > 2 && path[1] == ':' && (path[2] == '\\' || path[2] == '/')
	if !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, `\\`) && !drive {
		return "", cobracli.Syntax(fmt.Errorf("%q is not absolute, as a path on machine %q has to be",
			visible(path, ""), l.machine))
	}
	return path, nil
}

// hereOnly refuses --machine for a command that looks at this machine only.
func (c *control) hereOnly() error {
	if c.machine == "" {
		return nil
	}
	return cobracli.Syntax(errors.New("this command is about this machine, leave out --machine. " +
		"'qcrew machine status' checks the saved ones"))
}
