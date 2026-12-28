// Package cli holds the commands of qcrew that work with sessions and their
// servers.
package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const sessionUsage = `usage:
  qcrew session list [--output json]
                                list the sessions and whether they run
  qcrew session attach [NAME]   open the session in this terminal, start it if it does not run
  qcrew session restart [NAME]  replace the server of the session, its programs go on
  qcrew session stop [NAME]     end the session with all its programs
  qcrew session delete NAME     remove the files of a session that does not run

NAME is "default" if omitted. It has at most 64 letters, digits, '.', '_' and '-'.
A session runs in the background. It goes on when the terminal closes, until it is stopped.
Its programs also go on when its server crashes: the list then calls it "interrupted", and
attach or restart brings it back. "qcrew update" restarts the running sessions itself. After
another way of installing a new version, attach brings it in: it replaces an older server.
In an open session, ctrl+space (or ctrl+b) lists all actions, "Detach" among them.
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
	case cmd == "list" && lister(args) != nil:
		err = lister(args)(layout, stdout)
	case slices.Contains([]string{"attach", "restart", "stop"}, cmd) && len(args) <= 1, cmd == "delete" && len(args) == 1:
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
	var status exitStatus
	if errors.As(err, &status) {
		return int(status)
	}
	if err != nil {
		return fail(stderr, err)
	}
	return 0
}

// lister is how "session list" writes with these arguments, nil if they are wrong.
func lister(args []string) func(store.Layout, io.Writer) error {
	switch strings.Join(args, " ") {
	case "":
		return list
	case "--output json", "--output=json":
		return listJSON
	}
	return nil
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "qcrew:", err)
	return 1
}

func sessionState(s session.Info) string {
	switch {
	case s.Running:
		return "running"
	case s.Orphaned:
		return "interrupted" // the programs run without a server
	}
	return "stopped"
}

func listJSON(l store.Layout, stdout io.Writer) error {
	sessions, err := session.List(l)
	if err != nil {
		return err
	}
	out := output.Collection{Columns: []string{"name", "state", "notice"}}
	for _, s := range sessions {
		out.Rows = append(out.Rows, output.Row{"name": s.Name, "state": sessionState(s), "notice": s.Notice})
	}
	return output.Encode(stdout, output.FormatJSON, out)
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
		fmt.Fprintf(w, "%s\t%s\n", s.Name, sessionState(s))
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
		return attach(s, stdout)
	case "restart":
		done = "restarted"
		err = s.Restart()
	case "stop":
		done = "stopped"
		err = s.Stop()
	case "delete":
		done = "deleted"
		err = s.Delete()
	}
	var kept *session.KeptError
	if err == nil || errors.As(err, &kept) {
		fmt.Fprintf(stdout, "Session %q %s.\n", s.Name(), done)
		if kept != nil {
			for _, folder := range kept.Folders {
				fmt.Fprintf(stdout, "Still in use and kept: %s\n", folder)
			}
		}
		return nil
	}
	return err
}
