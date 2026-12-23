package release

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/transition"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// TransitionCommand is the first argument of a program that was just installed, followed by the version it replaces.
// It is a lasting contract: every installed version calls the next one with it.
const TransitionCommand = "transition"

// register lists the transitions of stored data in their order, each from the format before to the next one. One that
// was released keeps its ID and its meaning for good, so that any older version can be updated at once.
//
// They run during an update and at each start of a server. During an update, servers of the version before still run
// and save their sessions. So a transition only changes files that no server writes: the server itself reads the
// older formats of its session.
func register(store.Layout) []transition.Transition { return nil }

// Transition makes the transitions that the data below l still lacks. Without any it touches nothing. If one fails,
// the data is as before, unless the error says otherwise.
func Transition(ctx context.Context, l store.Layout, report io.Writer) error {
	return runTransitions(ctx, l, register, report)
}

func runTransitions(ctx context.Context, l store.Layout, register func(store.Layout) []transition.Transition, report io.Writer) error {
	root, err := filepath.Abs(l.Root)
	if err != nil {
		return err
	}
	l.Root = root
	steps := register(l)
	if len(steps) == 0 {
		return nil
	}
	err = transition.Run(ctx, steps, transition.Options{
		Log:     filepath.Join(l.State(), "transitions.json"),
		Backups: filepath.Join(l.State(), "transition-backups"),
		Version: buildinfo.Version, Report: report,
	})
	if errors.Is(err, transition.ErrBackupsKept) {
		fmt.Fprintln(report, err) // all are made, and the next run removes the backups
		return nil
	}
	if err != nil {
		return fmt.Errorf("bring the stored data to this version: %w", err)
	}
	return nil
}

// RunTransitionStep is the program that was just installed: it makes the transitions and returns the exit code that
// tells the installing program whether to go back.
func RunTransitionStep(stderr io.Writer) int { return transitionStep(register, stderr) }

func transitionStep(register func(store.Layout) []transition.Transition, stderr io.Writer) int {
	// An interrupt takes back what was made, where being ended would leave it.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	l, err := store.Home()
	if err == nil {
		err = runTransitions(ctx, l, register, io.Discard)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
	}
	return transitionCode(err)
}

// transitionCode asks for the previous program only if the data is as it was before.
func transitionCode(err error) int {
	var failed *transition.RunError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &failed) && !failed.RolledBack:
		return 1
	}
	return selfupdate.ExitTransitionReverted
}
