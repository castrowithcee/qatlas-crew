package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/server"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// RunServer runs "qcrew server NAME", which qcrew itself starts in the
// background, and returns the exit code when the server has stopped.
func RunServer(args []string, stderr io.Writer) int {
	runtime.UnlockOSThread() // a lock that internal/ui takes for its clients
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

	s, layout, code := background(session.ServerCommand, args, stderr)
	if s == nil {
		return code
	}
	release.CleanUp()
	if err := release.Transition(context.Background(), layout, stderr); err != nil {
		return fail(stderr, err)
	}
	agents, err := agent.Load(layout.AgentRules())
	if err != nil {
		return fail(stderr, err)
	}
	agents.UseCache(layout.AgentRulesCache())
	err = s.Host(func(l proto.Listener, log *slog.Logger) error {
		for _, id := range agents.IDs() {
			if l, _ := agents.Lookup(id); l.Warning != "" {
				// The warning itself can quote the file.
				log.Warn("own agent rules ignored, see qcrew agent explain", "agent", id)
			}
		}
		limits, err := store.LimitsFile()
		if err != nil {
			log.Warn("no shared limits of long files", "err", err)
		}
		srv := server.New(server.Options{
			LimitsFile: limits,
			Holder:     s.Holder, Logger: log, Version: buildinfo.Version, Agents: agents,
			Session: s.Name(), StateDir: s.StateDir(), SessionsDir: s.SessionsDir(), CacheDir: layout.Cache(), ConfigFile: layout.ConfigFile(),
			RuleClient: new(http.Client), AgentLink: s.AgentLink(), TempDir: s.TempDir(), RenewNode: true,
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

// background opens the session for a process that qcrew starts in the
// background as "qcrew ROLE NAME". Without a session it returns the exit code.
func background(role string, args []string, stderr io.Writer) (*session.Session, store.Layout, int) {
	if len(args) == 3 && args[1] == session.EnvironmentFlag {
		if err := session.AdoptEnvironment(args[2]); err != nil {
			return nil, store.Layout{}, fail(stderr, err)
		}
		args = args[:1]
	}
	if len(args) != 1 {
		fmt.Fprintf(stderr, "usage: qcrew %s NAME\n", role)
		return nil, store.Layout{}, 2
	}
	layout, err := store.Home()
	if err != nil {
		return nil, layout, fail(stderr, err)
	}
	s, err := session.Open(layout, args[0])
	if err != nil {
		return nil, layout, fail(stderr, err)
	}
	return s, layout, 0
}

// RunHolder runs "qcrew holder NAME", which the server starts to keep the
// programs of its session, and returns the exit code when the session has
// ended.
func RunHolder(args []string, stderr io.Writer) int {
	runtime.UnlockOSThread() // as in RunServer
	// Handled, not ignored: the programs would inherit that.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s, _, code := background(session.HolderCommand, args, stderr)
	if s == nil {
		return code
	}
	if err := s.Hold(ctx); err != nil && !errors.Is(err, session.ErrRunning) {
		return fail(stderr, err)
	}
	return 0
}
