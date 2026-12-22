// Package cli holds the commands of qcrew that work with sessions and their
// servers.
package cli

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const sessionUsage = `usage:
  qcrew session list           list the sessions and whether they run
  qcrew session attach [NAME]  start the session if it does not run, and check that it answers
  qcrew session stop [NAME]    end the session with all its programs
  qcrew session delete NAME    remove the files of a session that does not run

NAME is "default" if omitted. It has at most 64 letters, digits, '.', '_' and '-'.
A session runs in the background. It goes on when the terminal closes, until it is stopped.
`

// RunSession runs "qcrew session <args>" and returns the exit code.
func RunSession(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, sessionUsage)
		return 2
	}
	layout, err := store.Home()
	if err != nil {
		return fail(stderr, err)
	}
	cmd, args := args[0], args[1:]
	switch {
	case cmd == "help" || cmd == "--help" || cmd == "-h":
		fmt.Fprint(stdout, sessionUsage)
		return 0
	case cmd == "list" && len(args) == 0:
		err = list(layout, stdout)
	case (cmd == "attach" || cmd == "stop") && len(args) <= 1, cmd == "delete" && len(args) == 1:
		name := session.Default
		if len(args) == 1 {
			name = args[0]
		}
		var s *session.Session
		if s, err = session.Open(layout, name); err == nil {
			err = act(cmd, s, stdout)
		}
	default:
		fmt.Fprint(stderr, sessionUsage)
		return 2
	}
	if err != nil {
		return fail(stderr, err)
	}
	return 0
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "qcrew:", err)
	return 1
}

func list(l store.Layout, stdout io.Writer) error {
	sessions, err := session.List(l)
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Fprintln(stdout, "No sessions.")
		return nil
	}
	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tSTATE")
	for _, s := range sessions {
		state := "stopped"
		if s.Running {
			state = "running"
		}
		fmt.Fprintf(w, "%s\t%s\n", s.Name, state)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	for _, s := range sessions {
		if s.Notice != "" {
			fmt.Fprintf(stdout, "%s: %s\n", s.Name, s.Notice)
		}
	}
	return nil
}

func act(cmd string, s *session.Session, stdout io.Writer) error {
	done := ""
	var err error
	switch cmd {
	case "attach":
		done = "is running"
		err = attach(s)
	case "stop":
		done = "stopped"
		err = s.Stop()
	case "delete":
		done = "deleted"
		err = s.Delete()
	}
	if err == nil {
		fmt.Fprintf(stdout, "Session %q %s.\n", s.Name(), done)
	}
	return err
}

func attach(s *session.Session) error {
	conn, err := s.Start()
	if err != nil {
		return err
	}
	return conn.Close()
}
