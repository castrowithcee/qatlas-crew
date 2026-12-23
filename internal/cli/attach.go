package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/files"
	"github.com/castrowithcee/qatlas-crew/internal/ui/git"
	"github.com/castrowithcee/qatlas-crew/internal/ui/overview"
)

const (
	// endTimeout is how long a server may take from closing a connection to
	// its end.
	endTimeout  = 3 * time.Second
	endInterval = 50 * time.Millisecond
)

// attach shows a session in the terminal of this process, and starts it if it
// does not run.
func attach(s *session.Session, stdout io.Writer) error {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return errors.New("a session can only be opened in a terminal, but input or output is redirected")
	}
	width, height, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		return fmt.Errorf("the size of the terminal is unknown: %w", err)
	}
	dir, err := os.Getwd()
	if err != nil {
		dir = "" // the directory is gone, the server has one of its own
	}
	side, err := ui.LoadSidebar(s.ClientFile())
	if err != nil {
		fmt.Fprintf(stdout, "The sidebar has its default looks: %v\n", err)
	}
	side.Alerts, side.Prompts, side.Narrow = alerts(s, stdout)
	conn, err := s.Start(proto.CapScreenDelta)
	if err != nil {
		return err
	}
	room := ui.PaneRoom(width, height, side)
	c, err := client.Attach(conn, room, dir)
	if err != nil {
		return err
	}
	w := startWatchdog()
	repos := git.New(c)
	err = ui.Run(c, room, side, overview.New(c, repos), files.New(c), repos)
	w.stop()
	c.Close()
	err = farewell(s, err, stdout)
	sayKept(side.Prompts, stdout)
	return err
}

// sayKept says where the text of a prompt is that was still open at the end.
func sayKept(p *ui.Prompts, stdout io.Writer) {
	switch {
	case p.Kept != "":
		fmt.Fprintf(stdout, "Your unsaved prompt text is kept in %s\n", p.Kept)
	case p.Lost != nil:
		fmt.Fprintf(stdout, "Your unsaved prompt text could not be kept: %v\n", p.Lost)
	}
}

// farewell says why the session is no longer on the screen.
func farewell(s *session.Session, err error, stdout io.Writer) error {
	switch {
	case err == nil:
		fmt.Fprintf(stdout, "Detached. Session %q keeps running.\n", s.Name())
	case errors.Is(err, ui.ErrNoSpace):
		fmt.Fprintf(stdout, "The last space of session %q was closed.\n", s.Name())
	case !errors.Is(err, client.ErrClosed):
		return err
	case stopped(s) && s.HoldsPrograms():
		return fmt.Errorf("the server of session %q has ended, but its programs go on. Attach again, its log is %s", s.Name(), s.LogFile())
	case stopped(s):
		fmt.Fprintf(stdout, "Session %q has stopped. Its log is %s.\n", s.Name(), s.LogFile())
	default:
		return fmt.Errorf("%w. Session %q still runs, attach again", err, s.Name())
	}
	return nil
}

// stopped waits a moment for the end of a server that closed the connection.
func stopped(s *session.Session) bool {
	for end := time.Now().Add(endTimeout); time.Now().Before(end); time.Sleep(endInterval) {
		conn, err := s.Connect()
		if err == nil {
			_ = conn.Close()
			return false
		}
		if errors.Is(err, session.ErrNotRunning) || errors.Is(err, session.ErrUnknown) {
			return true
		}
	}
	return false
}
