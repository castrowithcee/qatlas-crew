// The checks before a machine is saved and the label it gets follow herdr
// (src/cli/machine.rs, Apache-2.0), see THIRD_PARTY_NOTICES.md.

package cli

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// reach tries to use a target and, if that needs a login, has ssh ask for it in
// the terminal and tries again.
func reach(ctx context.Context, s remote.SSH, terminal *os.File, stderr io.Writer, try func() error) error {
	err := try()
	if !errors.Is(err, remote.ErrAuthRequired) {
		return err
	}
	if terminal == nil {
		return fmt.Errorf("%w\nLogging in needs a terminal: run 'qcrew machine add' or 'qcrew machine reconnect' in one", err)
	}
	fmt.Fprintf(stderr, "Log in to %s.\n", s.Target)
	if err := s.Authenticate(ctx, terminal, stderr, stderr); err != nil {
		return err
	}
	return try()
}

// reopen is the command that opens a session on a target again.
func reopen(target, sshConfig, sessionName string) string {
	cmd := "qcrew --remote " + remote.Word(target)
	if sshConfig != "" {
		cmd += " --ssh-config " + remote.PathWord(sshConfig)
	}
	if sessionName != session.Default {
		cmd += " --session " + sessionName
	}
	return cmd
}

// check says why the session on the target cannot be used. It starts nothing.
func check(ctx context.Context, s remote.SSH, sessionName string) error {
	running, err := s.Running(ctx, sessionName)
	if err == nil && !running {
		err = fmt.Errorf("the server of session %q does not run there, start it with '%s'",
			sessionName, reopen(s.Target, s.Config, sessionName))
	}
	return err
}

type machineStatus struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

func (m *machines) status(args []string, f machineFlags) error {
	all, err := remote.Machines(m.layout)
	if len(args) == 1 {
		var one remote.Machine
		one, err = remote.Find(m.layout, args[0])
		all = []remote.Machine{one}
	}
	if err != nil {
		return err
	}
	rows := make([]machineStatus, len(all))
	var wg sync.WaitGroup
	for i, one := range all {
		rows[i] = machineStatus{ID: one.ID, Name: one.Name, Status: "disabled"}
		if !one.Enabled {
			continue
		}
		wg.Go(func() {
			err := check(context.Background(), m.ssh(one.Target, one.SSHConfig), one.Session)
			switch {
			case err == nil:
				rows[i].Status = "reachable"
				return
			case errors.Is(err, remote.ErrAuthRequired):
				rows[i].Status = "auth required"
			default:
				rows[i].Status = "error"
			}
			rows[i].Error = err.Error()
		})
	}
	wg.Wait()
	return m.writeStatus(rows, f.json)
}

// writeStatus returns exit status 1 if a machine cannot be used.
func (m *machines) writeStatus(rows []machineStatus, asJSON bool) error {
	failed := false
	for _, r := range rows {
		failed = failed || r.Error != ""
	}
	if asJSON {
		if err := m.json(rows); err != nil {
			return err
		}
	} else {
		for _, r := range rows {
			fmt.Fprintf(m.stdout, "%s\t%s\n", r.Name, r.Status)
			if r.Error != "" {
				fmt.Fprintf(m.stdout, "  %s\n", strings.ReplaceAll(r.Error, "\n", "\n  "))
			}
		}
		if len(rows) == 0 {
			fmt.Fprintln(m.stdout, "No saved machines.")
		}
	}
	if failed {
		return exitStatus(1)
	}
	return nil
}

func (m *machines) reconnect(args []string, _ machineFlags) error {
	one, err := remote.Find(m.layout, args[0])
	if err != nil {
		return err
	}
	ctx, s := context.Background(), m.ssh(one.Target, one.SSHConfig)
	try := func() error { return check(ctx, s, one.Session) }
	err = reach(ctx, s, m.terminal, m.stderr, try)
	if errors.Is(err, remote.ErrNotInstalled) {
		if offered := m.offer(s).run(ctx); offered != nil {
			return offered
		}
		err = try()
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(m.stdout, "Machine %q is reachable.\n", one.Name)
	return nil
}

func (m *machines) add(args []string, f machineFlags) error {
	target := args[0]
	if err := remote.CheckTarget(target); err != nil {
		return err
	}
	sshConfig, err := remote.OwnSSHConfig(f.sshConfig)
	if err != nil {
		return err
	}
	ctx, s := context.Background(), m.ssh(target, sshConfig)
	// Before the target is touched, as far as the name and the session are known by then.
	if f.name != "" || f.session != "" || m.terminal == nil {
		sessionName := cmp.Or(f.session, session.Default)
		if err := remote.CanAdd(m.layout, cmp.Or(f.name, remote.DefaultName(target, sessionName)), target, sessionName, sshConfig); err != nil {
			return notSaved(err)
		}
	}
	if err := m.offer(s).run(ctx); err != nil {
		return notSaved(err)
	}
	name, sessionName := f.name, f.session
	if sessionName == "" {
		var err error
		if sessionName, err = m.pickSession(ctx, s); err != nil {
			return notSaved(err)
		}
	}
	if name == "" {
		name = remote.DefaultName(target, sessionName)
	}
	// Before a server is started there.
	if err := remote.CanAdd(m.layout, name, target, sessionName, sshConfig); err != nil {
		return notSaved(err)
	}
	s.Renewed = func(r session.Renewal) {
		renewed, kept := ui.RenewalText(remote.Host(target), r)
		fmt.Fprintln(m.stderr, visible(renewed+kept, ""))
	}
	err = reach(ctx, s, m.terminal, m.stderr, func() error {
		conn, err := s.Connect(ctx, sessionName) // starts the server there
		if err == nil {
			_ = conn.Close()
		}
		return err
	})
	if err != nil {
		return notSaved(err)
	}
	one, err := remote.Add(m.layout, name, target, sessionName, sshConfig)
	if err != nil {
		return notSaved(err)
	}
	fmt.Fprintf(m.stdout, "Saved machine %q. The server of session %q runs there.\n", one.Name, one.Session)
	return nil
}

func notSaved(err error) error {
	hint := ""
	if errors.Is(err, remote.ErrNotInstalled) {
		hint = "\nInstall qcrew on the target first."
	}
	return fmt.Errorf("%w\nThe machine was not saved.%s", err, hint)
}

// pickSession is the session to save if none is named: in a terminal the one
// that runs on the target, asked for if several do, otherwise the default one.
func (m *machines) pickSession(ctx context.Context, s remote.SSH) (string, error) {
	if m.terminal == nil {
		return session.Default, nil
	}
	var names []string
	err := reach(ctx, s, m.terminal, m.stderr, func() (err error) {
		names, err = s.Sessions(ctx)
		return err
	})
	switch {
	case err != nil:
		return "", err
	case len(names) == 0:
		return session.Default, nil
	case len(names) == 1:
		return names[0], nil
	}
	fmt.Fprintf(m.stderr, "Running sessions on %s:\n", s.Target)
	for i, name := range names {
		fmt.Fprintf(m.stderr, "  %d) %s\n", i+1, name)
	}
	fmt.Fprint(m.stderr, "Number of the session, nothing to cancel: ")
	line, err := bufio.NewReader(m.stdin).ReadString('\n')
	n, numErr := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || numErr != nil || n < 1 || n > len(names) {
		return "", errors.New("no session was chosen")
	}
	return names[n-1], nil
}
