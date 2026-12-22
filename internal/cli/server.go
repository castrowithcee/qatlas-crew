package cli

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/server"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// RunServer runs "qcrew server NAME", which qcrew itself starts in the
// background, and returns the exit code when the server has stopped.
func RunServer(args []string, stderr io.Writer) int {
	// Before the signals: a launcher is to end with them.
	if len(args) == 3 && args[1] == session.LauncherFlag {
		if err := session.RunLauncher(args[0], args[2]); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	// Handled, not ignored: the programs of the server would inherit that.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	if len(args) == 3 && args[1] == session.EnvironmentFlag {
		if err := session.AdoptEnvironment(args[2]); err != nil {
			return fail(stderr, err)
		}
		args = args[:1]
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: qcrew server NAME")
		return 2
	}
	layout, err := store.Home()
	if err != nil {
		return fail(stderr, err)
	}
	agents, err := agent.Load(layout.AgentRules())
	if err != nil {
		return fail(stderr, err)
	}
	agents.UseCache(layout.AgentRulesCache())
	s, err := session.Open(layout, args[0])
	if err != nil {
		return fail(stderr, err)
	}
	err = s.Host(func(l proto.Listener, log *slog.Logger) error {
		for _, id := range agents.IDs() {
			if l, _ := agents.Lookup(id); l.Warning != "" {
				// The warning itself can quote the file.
				log.Warn("own agent rules ignored, see qcrew agent explain", "agent", id)
			}
		}
		srv := server.New(server.Options{
			Starter: pty.Native{}, Logger: log, Version: buildinfo.Version, Agents: agents,
			RuleClient: new(http.Client),
			Session:    s.Name(), StateDir: s.StateDir(), ConfigFile: layout.ConfigFile(),
		})
		go func() {
			log.Info("signal received", "signal", (<-stop).String())
			srv.Interrupt()
		}()
		return srv.Serve(l)
	})
	if err != nil && !errors.Is(err, session.ErrRunning) {
		return fail(stderr, err)
	}
	return 0
}
